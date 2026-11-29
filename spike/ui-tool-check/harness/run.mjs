// Runs every runtime tool against every fixture of its rule and writes
// results/runtime.json plus a summary on stdout. Each (tool, fixture, viewport)
// gets a fresh browser context, so one tool's scrolling or focusing never
// leaks into the next. Times cover the tool call only, not page load.
//
//   node harness/run.mjs            all rules
//   node harness/run.mjs r2-tap     one rule

import { createServer } from 'node:http';
import { readFile, readdir, writeFile, mkdir } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright';
import { AxeBuilder } from '@axe-core/playwright';
import { findIssues, formatFinding } from '@codepress/interactions-playwright';
import { customMatchers } from '@spelech/playwright-layout-inspector/matchers';
import { checkShadows } from '../checks/shadow.mjs';
import { checkTapTargets } from '../checks/tap-target.mjs';
import { checkOverflow } from '../checks/overflow.mjs';
import { checkOverlap } from '../checks/overlap.mjs';

const require = createRequire(import.meta.url);
const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, '..');
const fixtures = path.join(root, 'fixtures');

// axe: append the 44 px configuration to the axe source the builder injects.
const axeSource =
  require('axe-core').source +
  `;axe.configure({checks:[{id:'target-size',options:{minSize:44}}],` +
  `rules:[{id:'target-size',enabled:true,any:['target-size']}]});`;

const own = (fn) => async (page) => (await fn(page)).map((f) => `${f.selector}: ${f.message}`);
const codepress = (options) => async (page) =>
  (await findIssues(page, options)).map((f) => formatFinding(f));
const inspector = (matcher, options) => async (page) => {
  const r = await customMatchers[matcher].call({ isNot: false }, page, options);
  return r.pass ? [] : r.message().split('\n').slice(1).map((l) => l.trim()).filter(Boolean);
};

const MOBILE = [{ width: 390, height: 844 }];
const BOTH = [{ width: 390, height: 844 }, { width: 320, height: 568 }];

const RULES = {
  'r1-shadow': {
    viewports: MOBILE,
    tools: {
      'own: checks/shadow.mjs': own(checkShadows),
    },
  },
  'r2-tap': {
    viewports: MOBILE,
    tools: {
      '@axe-core/playwright target-size minSize 44': async (page) => {
        const r = await new AxeBuilder({ page, axeSource }).withRules(['target-size']).analyze();
        return r.violations.flatMap((v) => v.nodes.map((n) => `${n.target.join(' ')}: ${n.failureSummary.replace(/\s+/g, ' ')}`));
      },
      '@codepress/interactions-playwright small_tap_target 44 touch': codepress({
        checks: ['small_tap_target'], minTapTargetPx: 44, touch: true,
      }),
      '@spelech/playwright-layout-inspector toHaveTouchFriendlyTargets 44': inspector('toHaveTouchFriendlyTargets', { minSize: 44 }),
      'own: checks/tap-target.mjs': own((p) => checkTapTargets(p, 44)),
    },
  },
  'r3-overflow': {
    viewports: BOTH,
    tools: {
      '@codepress/interactions-playwright page_h_scroll': codepress({ checks: ['page_h_scroll'] }),
      '@codepress/interactions-playwright page_h_scroll+spill': codepress({ checks: ['page_h_scroll', 'spill'] }),
      '@spelech/playwright-layout-inspector toHaveNoLayoutOverflow': inspector('toHaveNoLayoutOverflow'),
      '@spelech/playwright-layout-inspector toHaveNoContainerOverflow': inspector('toHaveNoContainerOverflow'),
      'own: checks/overflow.mjs': own(checkOverflow),
    },
  },
  'r4-overlap': {
    viewports: BOTH,
    tools: {
      '@codepress/interactions-playwright overlap': codepress({ checks: ['overlap'] }),
      '@spelech/playwright-layout-inspector toHaveNoElementCollisions': inspector('toHaveNoElementCollisions'),
      '@spelech/playwright-layout-inspector toHaveNoOccludedActions': inspector('toHaveNoOccludedActions'),
      '@spelech/playwright-layout-inspector toHaveNoStickyOcclusion': inspector('toHaveNoStickyOcclusion'),
      'own: checks/overlap.mjs': own(checkOverlap),
    },
  },
};

const TYPES = { '.html': 'text/html', '.css': 'text/css' };
const server = createServer(async (req, res) => {
  const file = path.join(fixtures, path.normalize(decodeURIComponent(new URL(req.url, 'http://x').pathname)));
  if (!file.startsWith(fixtures + path.sep)) { res.writeHead(403).end(); return; }
  try {
    const body = await readFile(file);
    res.writeHead(200, { 'content-type': TYPES[path.extname(file)] ?? 'application/octet-stream' }).end(body);
  } catch {
    res.writeHead(404).end();
  }
});
await new Promise((ok) => server.listen(0, '127.0.0.1', ok));
const base = `http://127.0.0.1:${server.address().port}`;

const only = process.argv[2];
const browser = await chromium.launch();
const results = [];
try {
  for (const [rule, { viewports, tools }] of Object.entries(RULES)) {
    if (only && only !== rule) continue;
    const cases = (await readdir(path.join(fixtures, rule))).filter((f) => f.endsWith('.html')).sort();
    for (const [tool, run] of Object.entries(tools)) {
      for (const file of cases) {
        for (const viewport of viewports) {
          const context = await browser.newContext({ viewport, hasTouch: true });
          const page = await context.newPage();
          await page.goto(`${base}/${rule}/${file}`);
          await page.waitForSelector('html[data-ready]', { state: 'attached' });
          await page.evaluate(() => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(ok))));
          const started = performance.now();
          let findings;
          let error = null;
          try {
            findings = await run(page);
          } catch (e) {
            error = String(e?.message ?? e).split('\n')[0];
            findings = [];
          }
          const ms = performance.now() - started;
          await context.close();
          const expectBad = file.startsWith('bad-');
          const flagged = findings.length > 0;
          results.push({
            rule, tool, fixture: file, viewport: `${viewport.width}x${viewport.height}`,
            expected: expectBad ? 'fail' : 'pass', flagged, correct: !error && flagged === expectBad,
            ms: Math.round(ms), error, findings,
          });
        }
      }
    }
  }
} finally {
  await browser.close();
  server.close();
}

await mkdir(path.join(root, 'results'), { recursive: true });
const out = path.join(root, 'results', only ? `runtime-${only}.json` : 'runtime.json');
await writeFile(out, JSON.stringify(results, null, 2) + '\n');

for (const r of results) {
  const mark = r.error ? 'ERROR' : r.correct ? 'ok   ' : 'MISS ';
  console.log(`${mark} ${r.rule} | ${r.tool} | ${r.fixture} @${r.viewport} | expected ${r.expected}, ${r.flagged ? 'flagged' : 'clean'} | ${r.ms} ms${r.error ? ' | ' + r.error : ''}`);
}
console.log(`\nwrote ${path.relative(root, out)}`);

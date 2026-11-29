// Runs one of the checks on local HTML files at the given viewport widths and
// prints reviewdog's rdjsonl format (one Diagnostic per line) on stdout.
// Exits 1 when there is any finding, 0 when there is none.
//
//   node checks/cli.mjs <shadow|tap-target|overflow|overlap> [--widths 390,320] <file.html>...
//   node checks/cli.mjs overflow --widths 390,320 page.html | reviewdog -f=rdjsonl -name=ui-checks -reporter=local -filter-mode=nofilter

import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { chromium } from 'playwright';
import { checkShadows } from './shadow.mjs';
import { checkTapTargets } from './tap-target.mjs';
import { checkOverflow } from './overflow.mjs';
import { checkOverlap } from './overlap.mjs';

const CHECKS = { shadow: checkShadows, 'tap-target': checkTapTargets, overflow: checkOverflow, overlap: checkOverlap };
const HEIGHT = { 390: 844, 320: 568 };

const args = process.argv.slice(2);
const name = args.shift();
const check = CHECKS[name];
let widths = [390];
const i = args.indexOf('--widths');
if (i !== -1) widths = args.splice(i, 2)[1].split(',').map(Number);
if (!check || args.length === 0 || widths.some((w) => !Number.isInteger(w) || w <= 0)) {
  console.error(`usage: node checks/cli.mjs <${Object.keys(CHECKS).join('|')}> [--widths 390,320] <file.html>...`);
  process.exit(2);
}

const browser = await chromium.launch();
let count = 0;
try {
  for (const file of args) {
    for (const width of widths) {
      const context = await browser.newContext({ viewport: { width, height: HEIGHT[width] ?? 844 }, hasTouch: true });
      const page = await context.newPage();
      await page.goto(pathToFileURL(path.resolve(file)).href, { waitUntil: 'load' });
      await page.evaluate(() => new Promise((ok) => requestAnimationFrame(() => requestAnimationFrame(ok))));
      for (const f of await check(page)) {
        count++;
        console.log(JSON.stringify({
          message: `@${width}px ${f.selector}: ${f.message}`,
          location: { path: path.relative(process.cwd(), path.resolve(file)), range: { start: { line: 1, column: 1 } } },
          severity: 'ERROR',
          source: { name: 'ui-checks' },
          code: { value: f.rule },
        }));
      }
      await context.close();
    }
  }
} finally {
  await browser.close();
}
process.exit(count > 0 ? 1 : 0);

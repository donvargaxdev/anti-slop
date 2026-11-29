// Runs both rule-1 stylelint configurations over every fixtures/r1-shadow/*.css
// through the real CLI (three runs each, median wall time, startup included),
// and writes results/static.json plus a summary on stdout.

import { execFileSync } from 'node:child_process';
import { readdirSync, readFileSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const cli = path.join(root, 'node_modules', 'stylelint', 'bin', 'stylelint.mjs');
const dir = path.join(root, 'fixtures', 'r1-shadow');
const cssFiles = readdirSync(dir).filter((f) => f.endsWith('.css')).sort();
const TOOLS = {
  'stylelint-plugin-property block-properties': 'configs/stylelint-plugin-property.mjs',
  'stylelint rule-selector-property-disallowed-list': 'configs/stylelint-builtin.json',
};

mkdirSync(path.join(root, 'results'), { recursive: true });
const tmp = path.join(root, 'results', '.stylelint-tmp.json');
const results = [];
for (const [tool, config] of Object.entries(TOOLS)) {
  const times = [];
  let report;
  for (let i = 0; i < 3; i++) {
    const started = performance.now();
    try {
      execFileSync(process.execPath, [cli, '--config', config, '--formatter', 'json', '--output-file', tmp, 'fixtures/r1-shadow/*.css'], { cwd: root, stdio: 'pipe' });
    } catch (e) {
      if (e.status !== 2) throw e; // 2 = lint problems found
    }
    times.push(performance.now() - started);
    report = JSON.parse(readFileSync(tmp, 'utf8'));
  }
  rmSync(tmp);
  times.sort((a, b) => a - b);
  for (const file of cssFiles) {
    const entry = report.find((r) => path.basename(r.source) === file);
    const findings = (entry?.warnings ?? []).map((w) => `${file}:${w.line}:${w.column} ${w.text}`);
    const expectBad = file.startsWith('bad-');
    results.push({
      rule: 'r1-shadow', tool, fixture: file, expected: expectBad ? 'fail' : 'pass',
      flagged: findings.length > 0, correct: findings.length > 0 === expectBad, findings,
    });
  }
  results.push({ tool, medianMsAllFiles: Math.round(times[1]), files: cssFiles.length });
}
writeFileSync(path.join(root, 'results', 'static.json'), JSON.stringify(results, null, 2) + '\n');
for (const r of results) {
  if (r.medianMsAllFiles) console.log(`time  ${r.tool}: median ${r.medianMsAllFiles} ms for ${r.files} files (CLI, 3 runs)`);
  else console.log(`${r.correct ? 'ok  ' : 'MISS'}  ${r.tool} | ${r.fixture} | expected ${r.expected}, ${r.flagged ? 'flagged' : 'clean'}`);
}

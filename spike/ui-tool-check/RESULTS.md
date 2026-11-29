# UI lint tool check: results

This spike tests which existing tools enforce four UI rules deterministically, with no LLM or
visual-AI judging. Where no tool passed every case, it adds the smallest Playwright check that
does. Everything below was run in this directory on 2026-11-29. Anything not run is marked
NOT_RUN.

## Setup

| Item | Version | Licence |
| --- | --- | --- |
| Node.js / npm | 22.23.5 / 10.9.9 | |
| playwright, playwright-core, @playwright/test | 1.63.0 | Apache-2.0 |
| Browser | Playwright 1.63.0's pre-installed headless build, revision 1243 | |
| stylelint | 18.1.0 | MIT |
| stylelint-plugin-property | 1.3.1 | MIT |
| @axe-core/playwright, axe-core | 4.14.1 | MPL-2.0 |
| @codepress/interactions-playwright (pulls @codepress/interactions-browser 1.5.0) | 1.3.0 | Apache-2.0 |
| @spelech/playwright-layout-inspector | 1.0.0 | MIT |
| @projectwallace/stylelint-plugin | 1.1.1 | MIT |
| reviewdog (built with `go install …/cmd/reviewdog@v0.21.0`, outside this directory) | v0.21.0 | MIT |

Every package is pinned exactly in `package.json` (`.npmrc` sets `save-exact`). `package-lock.json`
is npm's exact lockfile. Playwright is pinned to 1.63.0 because that release matches the browser
already installed on the VM.

### Layout

- `fixtures/r1-shadow/`, `fixtures/r2-tap/`, `fixtures/r3-overflow/`, `fixtures/r4-overlap/`: one
  static page per case, named `bad-*` (must fail) or `good-*` (must pass). Rule 1 pages link their
  own `.css` file, so the stylelint rules lint the same CSS the browser renders. A page that has
  to scroll, open a dialog or show a popover does it in an inline script before it sets
  `html[data-ready]`.
- `fixtures/wallace-font-sizes/`: the font-size counting check.
- `checks/shadow.mjs`, `checks/tap-target.mjs`, `checks/overflow.mjs`, `checks/overlap.mjs`: the
  Playwright checks written for this spike. Each one is `check(page) → findings[]`.
- `checks/cli.mjs`: runs one check on local HTML files and prints reviewdog's rdjsonl format.
- `configs/`: the stylelint configurations under test.
- `harness/run.mjs`: puts every runtime tool against every fixture of its rule, with a fresh
  browser context per tool, fixture and viewport. It writes `results/runtime.json`, and its
  console log is in `results/runtime.log`.
- `harness/run-static.mjs`: runs the two stylelint configurations through the CLI and writes
  `results/static.json`.

### Reproduce

```sh
cd spike/ui-tool-check
npm ci
node harness/run.mjs          # rules 1–4 at runtime: 120 runs, ~18 s wall time
node harness/run-static.mjs   # rule 1 static: both stylelint configurations, 3 CLI runs each
```

One rule alone: `node harness/run.mjs r2-tap` (also `r1-shadow`, `r3-overflow`, `r4-overlap`).
The harness ran three times with identical verdicts.

Viewports: rules 1 and 2 at 390×844, rules 3 and 4 at 390×844 and 320×568. Every context uses
`hasTouch: true`. Times are the tool call alone, page load excluded, and the median per page is
shown. Stylelint times are the whole CLI run over all 10 rule-1 CSS files, startup included,
median of 3.

"Score" counts correct verdicts out of fixture × viewport runs. A miss is a bad case the tool
did not flag, or a good case it flagged.

## Rule 1: shadows only on floating elements

Fixtures: `bad-card`, `bad-badge-absolute` (a `position:absolute` badge), `bad-pseudo` (a shadow
on `::after`), `bad-card-named-menu` (a static card whose class name contains "menu"),
`bad-grouped-selector` (`.card, dialog { box-shadow }`), `good-dialog` (open modal `<dialog>`),
`good-popover` (open `[popover]`), `good-menu` (`role=menu`, absolute), `good-toast`
(`role=status`, fixed), `good-tooltip` (`role=tooltip`, absolute).

| Tool | Version | Licence | Score | Misses | Time | Output | reviewdog |
| --- | --- | --- | --- | --- | --- | --- | --- |
| stylelint-plugin-property `plugin-property/block-properties` with `detailedProperties.exceptions.selectors` (`configs/stylelint-plugin-property.mjs`) | 1.3.1 on stylelint 18.1.0 | MIT | 9/10 | `bad-card-named-menu` (the class name matches the allow-list) | 180 ms CLI, 10 files | stylelint formatters: string, compact, unix, json, tap, verbose, written to **stderr** | Yes via `--formatter unix` and `-efm="%f:%l:%c: %m"` (tested). The built-in `-f=stylelint` preset parsed nothing from stylelint 18's string output (tested). No SARIF, rdjson or checkstyle formatter is built in |
| stylelint built-in `rule-selector-property-disallowed-list` with `"/^(?!.*(popover\|dialog\|menu\|toast\|tooltip)).*/": ["box-shadow"]` (`configs/stylelint-builtin.json`) | 18.1.0 | MIT | 8/10 | `bad-card-named-menu`; `bad-grouped-selector` (the regex is tested against the whole selector list, so `dialog` anywhere exempts `.card`) | 180 ms CLI, 10 files | as above | as above (tested) |
| Own runtime check `checks/shadow.mjs` | spike | project | **10/10** | none | 3 ms per page | findings array; `checks/cli.mjs` prints rdjsonl | Yes, `-f=rdjsonl` (tested) |

No existing runtime tool was found, as expected, so the runtime check was written for this
spike. It flags a rendered element (or its `::before`/`::after`, when its `content` is not
`none`) whose computed `box-shadow` is not `none`, unless the element or an ancestor matches
`:modal`, `:popover-open`, `dialog[open]` or one of the roles dialog, alertdialog, menu, listbox,
tooltip, status or alert, or has `position:fixed`. It caught the absolute badge and the
`::after` shadow, and passed all five floating cases.

Problems found with stylelint-plugin-property:

- Loading it by name fails on stylelint 18: `stylelint requires plugins to expose a ruleName`.
  Its CommonJS entry exports only `exports.default = [rule]`, and it was built against
  stylelint 13. The working configuration imports the package and passes
  `plugins: pluginProperty.default`.
- Without `mode: 'block'` every file reports `Invalid options object`, although the README marks
  `mode` optional.
- Both static rules can only see selector names. They cannot see `position`, roles or open state,
  so a name collision either way goes unnoticed.

Commands:

```sh
npx stylelint --config configs/stylelint-plugin-property.mjs --formatter unix "fixtures/r1-shadow/*.css"
npx stylelint --config configs/stylelint-builtin.json        --formatter unix "fixtures/r1-shadow/*.css"
npx stylelint --config configs/stylelint-builtin.json --formatter unix "fixtures/r1-shadow/*.css" 2>&1 \
  | reviewdog -efm="%f:%l:%c: %m" -name=stylelint -reporter=local -filter-mode=nofilter -fail-level=any
node checks/cli.mjs shadow fixtures/r1-shadow/*.html \
  | reviewdog -f=rdjsonl -name=ui-checks -reporter=local -filter-mode=nofilter -fail-level=any
```

## Rule 2: tap targets of at least 44×44 px

Fixtures: `bad-icon-32` (32 px icon button), `bad-spaced-30` (two 30 px buttons 240 px apart),
`good-icon-44`, `good-inline-link` (a link inside a sentence, which is exempt).

| Tool | Version | Licence | Score | Misses | Time | Output | reviewdog |
| --- | --- | --- | --- | --- | --- | --- | --- |
| @axe-core/playwright `target-size`, `minSize: 44` | 4.14.1 | MPL-2.0 | **4/4** | none | 262 ms per page | `AxeResults` JSON object in-process (`violations[].nodes[]`) | No native format; no file:line. Needs a converter (not tested) |
| @codepress/interactions-playwright `layout.small_tap_target`, `minTapTargetPx: 44`, `touch: true` | 1.3.0 | Apache-2.0 | 3/4 | `good-inline-link` flagged, but its evidence carries `inline_in_text`, so a filter on that flag would pass it (filter not tested) | 13 ms per page | `Finding[]` objects; `formatFinding` gives one text line with a fingerprint | No native format; no file:line (not tested) |
| @spelech/playwright-layout-inspector `toHaveTouchFriendlyTargets({ minSize: 44 })` | 1.0.0 | MIT | 3/4 | `good-inline-link` flagged (113×17 px); the matcher has no inline exemption | 44 ms per page | matcher message text; `LayoutInspector.audit()` returns a JSON object | No native format (not tested) |
| Own check `checks/tap-target.mjs` | spike | project | 4/4 | none | 3 ms per page | rdjsonl via `checks/cli.mjs` | Yes (tested) |

All three tools flagged the two widely spaced 30 px buttons, so spacing did not exempt them at
44 px.

The axe configuration is appended to the axe source that the builder injects, because
`AxeBuilder` has no `configure` method (from `harness/run.mjs`):

```js
const axeSource = require('axe-core').source +
  `;axe.configure({checks:[{id:'target-size',options:{minSize:44}}],` +
  `rules:[{id:'target-size',enabled:true,any:['target-size']}]});`;
const results = await new AxeBuilder({ page, axeSource }).withRules(['target-size']).analyze();
// fail when results.violations.length > 0
```

## Rule 3: no horizontal overflow at 390 and 320 px

Fixtures: `bad-fixed-600`; `bad-clipped-hidden` (a 600 px element cut off by its
`overflow:hidden` parent); `bad-body-overflow-hidden` (600 px element, `overflow-x:hidden` on
`html, body`); `good-table-scroll` (900 px table in an `overflow-x:auto` wrapper); `good-plain`;
`good-full-bleed` (a band with `margin: 0 -16px` that spills into the body padding but stays
inside the viewport). I treated the two clipped cases as bad, because the content is cut off.

| Tool | Version | Licence | Score | Misses | Time | Output | reviewdog |
| --- | --- | --- | --- | --- | --- | --- | --- |
| @codepress/interactions-playwright `layout.page_h_scroll` | 1.3.0 | Apache-2.0 | 10/12 | `bad-clipped-hidden` @390, @320 | 11 ms per page | `Finding[]` / text lines | No native format (not tested) |
| @codepress/interactions-playwright `page_h_scroll` + `spill` | 1.3.0 | Apache-2.0 | **12/12** | none | 10 ms per page | as above | as above |
| @spelech/playwright-layout-inspector `toHaveNoLayoutOverflow` | 1.0.0 | MIT | 8/12 | `good-table-scroll` @390, @320 (flags the table inside the scroller); `good-full-bleed` @390, @320 | 24 ms per page | matcher text with ANSI colour codes, plus fix suggestions | No native format (not tested) |
| @spelech/playwright-layout-inspector `toHaveNoContainerOverflow` | 1.0.0 | MIT | 10/12 | `good-full-bleed` @390, @320 | 24 ms per page | as above | as above |
| Own check `checks/overflow.mjs` | spike | project | **12/12** | none | 2 ms per page | rdjsonl via `checks/cli.mjs` | Yes (tested) |

codepress's `page_h_scroll` also caught `bad-body-overflow-hidden`: it reports the document
width (616 px) even when the root hides the scrollbar.

## Rule 4: no overlapping elements at 390 and 320 px

Fixtures: `bad-sticky-header` (scrolled 130 px, so text sits under a sticky header);
`bad-covered-button` (an absolutely positioned box over a button); `bad-labels-overlap`;
`good-open-dialog` (open modal dialog over the page); `good-popover-over-text` (an open popover
over page text); `good-plain`.

| Tool | Version | Licence | Score | Misses | Time | Output | reviewdog |
| --- | --- | --- | --- | --- | --- | --- | --- |
| @codepress/interactions-playwright `layout.overlap` | 1.3.0 | Apache-2.0 | 10/12 | `bad-sticky-header` @390, @320. Its README says content scrolled under a sticky or fixed element is not reported, by design | 11 ms per page | `Finding[]` / text lines; `data-layout-allow-overlap` allows a designed pair in markup | No native format (not tested) |
| @spelech/playwright-layout-inspector `toHaveNoElementCollisions` | 1.0.0 | MIT | 10/12 | `good-popover-over-text` @390, @320 (box-intersection test, no exemption for overlays) | 26 ms per page | matcher text | No native format (not tested) |
| @spelech/playwright-layout-inspector `toHaveNoOccludedActions` | 1.0.0 | MIT | 6/12 | misses `bad-labels-overlap` and `bad-sticky-header` (it checks controls only); flags `good-open-dialog` (button behind the modal) | 26 ms per page | matcher text | as above |
| @spelech/playwright-layout-inspector `toHaveNoStickyOcclusion` | 1.0.0 | MIT | 6/12 | misses all three bad cases, including `bad-sticky-header` | 27 ms per page | matcher text | as above |
| Own check `checks/overlap.mjs` | spike | project | **12/12** | none | 3 ms per page | rdjsonl via `checks/cli.mjs` | Yes (tested) |

The own check probes the centre and four inset corners of every text line box and every control
in the viewport with `elementFromPoint`. A point owned by an unrelated element is a finding.
While a modal is open, only the modal's contents are checked, and an open popover may cover the
page.

As written, this rule flags any page scrolled under a sticky header. That is what the fixture
asks for, but on real pages it will fire on most scrolled screens. A narrower rule may suit
better: for example, only the focused element or an anchor target must not be hidden, and
scrolled states are checked only at those points.

## Also checked

### `mise.lock` integrity for an `npm:` tool: NOT_RUN

The requester skipped this check during the spike and reported that it was confirmed elsewhere,
so no mise result is recorded here.

### `@projectwallace/stylelint-plugin` `max-unique-font-sizes`: counts per file

`configs/stylelint-wallace-font-sizes.json` sets `"projectwallace/max-unique-font-sizes": 3`.

| Input | Sizes | Result |
| --- | --- | --- |
| `one.css` (12, 14 px) and `two.css` (16, 18 px) in one run | 4 across files, 2 per file | **pass**, exit 0: no cross-file count |
| `control-four-sizes.css` (12, 14, 16, 18 px) | 4 in one file | fail, exit 2: `Expected no more than 3 unique font sizes but found 4` |
| `cat one.css two.css` piped to `--stdin-filename all.css` | 4 in one stream | fail, exit 2 |

To count across files, lint the bundled CSS or concatenate the files into stdin.

```sh
npx stylelint --config configs/stylelint-wallace-font-sizes.json --formatter unix \
  fixtures/wallace-font-sizes/one.css fixtures/wallace-font-sizes/two.css
npx stylelint --config configs/stylelint-wallace-font-sizes.json --formatter unix \
  fixtures/wallace-font-sizes/control-four-sizes.css
cat fixtures/wallace-font-sizes/one.css fixtures/wallace-font-sizes/two.css \
  | npx stylelint --config configs/stylelint-wallace-font-sizes.json --formatter unix --stdin-filename all.css
```

### Determinism

Every tool here measures DOM geometry or computed styles. None of them calls a model or compares
images. The codepress Playwright helper imports only the SDK's `detect` and `page-script`
modules, so the SDK's network sink is not on this path. The layout inspector's only external
URLs are in its HTML report generator, which this spike does not call. The inspector's `audit()`
also focuses up to five controls to check focus indicators, which can scroll the page, so the
harness gives each tool a fresh context.

## Recommendation

| Rule | Use | Configuration / file |
| --- | --- | --- |
| 1. Shadows only on floating elements | **Own check** as the gate. Optionally add stylelint-plugin-property as a fast pre-commit hint: it beat the built-in rule on grouped selectors, but it is a stylelint-13-era package that needs the workaround in the config | `checks/shadow.mjs`, run at 390 px (`node checks/cli.mjs shadow …`). Optional: `configs/stylelint-plugin-property.mjs` |
| 2. Tap targets ≥ 44 px | **@axe-core/playwright 4.14.1** `target-size` with `minSize: 44`: an existing tool that passed every case. Licence MPL-2.0 | the `axeSource` snippet above; fail on any `violations` |
| 3. No horizontal overflow | **@codepress/interactions-playwright 1.3.0** with `checks: ['page_h_scroll', 'spill']` at 390 and 320 px: an existing tool that passed every case. `spill` also reports content spilling out of any container inside the viewport, which goes beyond this rule. Only the full-bleed case tested that | `findIssues(page, { checks: ['page_h_scroll', 'spill'] })`; fail when non-empty. Fallback: `checks/overflow.mjs` |
| 4. No overlapping elements | **Own check**: no existing tool passed every case. codepress came closest (10/12) and skips text under a sticky header by design | `checks/overlap.mjs` at 390 and 320 px (`node checks/cli.mjs overlap --widths 390,320 …`) |

For reviewdog, the own checks already print rdjsonl. Stylelint needs
`--formatter unix … 2>&1 | reviewdog -efm="%f:%l:%c: %m"`. axe and codepress return objects in
the test process, so a few lines of test code must turn their findings into rdjsonl. No such
converter was written or tested here.

### Known limits of the own checks (not exercised by the fixtures)

- `shadow.mjs` ignores `filter: drop-shadow()` and `text-shadow`. It counts an `inset` shadow,
  such as a focus ring or an input border, as a shadow. It sees only the state the page is in,
  so a `:hover` or `:focus` shadow is missed unless the test puts the page in that state.
- `tap-target.mjs` measures the element's own box. It does not count a hit area enlarged by a
  pseudo-element or a wrapping `<label>`.
- `overflow.mjs` would flag an element deliberately parked off-screen (for example at
  `left: -9999px`).
- `overlap.mjs` samples five points per box. `elementFromPoint` skips `pointer-events: none`
  layers, so a cover with that style is missed. Text clipped by an `overflow:hidden` ancestor may
  be reported as covered by what is behind it.

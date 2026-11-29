// Rule 2: every rendered, enabled interactive target is at least 44 x 44 CSS px.
// Spacing does not exempt a small target. The one exemption is an inline link
// inside a run of text (WCAG 2.5.8's inline exception): an <a> whose display is
// inline and whose nearest block ancestor has text outside the link.

function inPage(minSize) {
  const TARGETS =
    'a[href], button, input:not([type="hidden"]), select, textarea, summary, ' +
    '[role="button"], [role="link"], [role="checkbox"], [role="radio"], [role="switch"], ' +
    '[role="tab"], [role="menuitem"], [tabindex]:not([tabindex="-1"])';
  const path = (el) => {
    const parts = [];
    for (let n = el; n && n.nodeType === 1 && n !== document.documentElement; n = n.parentElement) {
      if (n.id) { parts.unshift(`#${n.id}`); break; }
      const same = n.parentElement ? [...n.parentElement.children].filter((c) => c.tagName === n.tagName) : [];
      const nth = same.length > 1 ? `:nth-of-type(${same.indexOf(n) + 1})` : '';
      const cls = n.classList.length ? `.${[...n.classList].join('.')}` : '';
      parts.unshift(n.tagName.toLowerCase() + cls + nth);
    }
    return parts.join(' > ');
  };
  const inlineInText = (el) => {
    if (el.tagName !== 'A' || getComputedStyle(el).display !== 'inline') return false;
    let block = el.parentElement;
    while (block && getComputedStyle(block).display.startsWith('inline')) block = block.parentElement;
    if (!block) return false;
    return block.textContent.replace(el.textContent, '').trim().length > 0;
  };
  const findings = [];
  for (const el of document.querySelectorAll(TARGETS)) {
    if (el.getClientRects().length === 0 || el.disabled) continue;
    if (getComputedStyle(el).visibility === 'hidden') continue;
    if (inlineInText(el)) continue;
    const r = el.getBoundingClientRect();
    if (r.width + 0.5 < minSize || r.height + 0.5 < minSize) {
      findings.push({
        rule: 'tap-target-44',
        selector: path(el),
        message: `target is ${r.width.toFixed(1)}x${r.height.toFixed(1)} px, below ${minSize}x${minSize} px`,
      });
    }
  }
  return findings;
}

export async function checkTapTargets(page, minSize = 44) {
  return page.evaluate(inPage, minSize);
}

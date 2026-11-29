// Rule 1, runtime: a computed box-shadow is allowed only on floating elements.
// An element (or its ::before / ::after) may carry a shadow only when it, or an
// ancestor, is a modal, an open popover, an open dialog, has one of the floating
// roles, or is position:fixed. Everything else with a shadow is a finding.

function inPage() {
  const FLOATING =
    ':modal, :popover-open, dialog[open], [role="dialog"], [role="alertdialog"], ' +
    '[role="menu"], [role="listbox"], [role="tooltip"], [role="status"], [role="alert"]';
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
  const fixed = (el) => {
    for (let n = el; n; n = n.parentElement) if (getComputedStyle(n).position === 'fixed') return true;
    return false;
  };
  const floating = (el) => el.closest(FLOATING) !== null || fixed(el);
  const findings = [];
  for (const el of document.querySelectorAll('*')) {
    if (el.getClientRects().length === 0) continue; // not rendered
    for (const pseudo of [null, '::before', '::after']) {
      const cs = getComputedStyle(el, pseudo);
      if (pseudo && (cs.content === 'none' || cs.display === 'none')) continue;
      if (cs.boxShadow === 'none' || cs.visibility === 'hidden') continue;
      if (floating(el)) continue;
      findings.push({
        rule: 'shadow-on-floating-only',
        selector: path(el) + (pseudo ?? ''),
        message: `box-shadow "${cs.boxShadow}" on an element that is not floating`,
      });
    }
  }
  return findings;
}

export async function checkShadows(page) {
  return page.evaluate(inPage);
}

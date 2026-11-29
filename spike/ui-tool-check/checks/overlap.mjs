// Rule 4: no text or control is covered by an unrelated element.
// Samples the centre and four inset corners of every text line box and every
// control inside the viewport, and asks the browser which element is on top
// there (elementFromPoint). A point owned by another element that is neither
// an ancestor nor a descendant is a finding. Designed overlays are allowed:
// with a modal open only the modal's contents are checked, and anything in an
// open popover may cover the page.

function inPage() {
  const CONTROLS = 'a[href], button, input:not([type="hidden"]), select, textarea, summary, [role="button"]';
  const OVERLAY = ':modal, :popover-open';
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
  const vw = document.documentElement.clientWidth;
  const vh = document.documentElement.clientHeight;
  const scope = document.querySelector(':modal') ?? document.body;
  const related = (a, b) => a === b || a.contains(b) || b.contains(a);
  const findings = [];
  const seen = new Set();
  const probe = (owner, r, kind) => {
    const inset = Math.min(2, r.width / 4, r.height / 4);
    const points = [
      [(r.left + r.right) / 2, (r.top + r.bottom) / 2],
      [r.left + inset, r.top + inset], [r.right - inset, r.top + inset],
      [r.left + inset, r.bottom - inset], [r.right - inset, r.bottom - inset],
    ];
    for (const [x, y] of points) {
      if (x < 0 || y < 0 || x >= vw || y >= vh) continue;
      const hit = document.elementFromPoint(x, y);
      if (!hit || related(owner, hit)) continue;
      if (hit.closest(OVERLAY) && !owner.closest(OVERLAY)) continue; // designed overlay
      const key = `${path(owner)}|${path(hit)}`;
      if (seen.has(key)) return;
      seen.add(key);
      findings.push({
        rule: 'no-overlap',
        selector: path(owner),
        message: `${kind} at (${Math.round(x)}, ${Math.round(y)}) is covered by ${path(hit)}`,
      });
      return;
    }
  };
  const walker = document.createTreeWalker(scope, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const owner = node.parentElement;
    if (!node.data.trim() || !owner || owner.closest('script, style, head')) continue;
    if (getComputedStyle(owner).visibility === 'hidden') continue;
    range.selectNodeContents(node);
    for (const r of range.getClientRects()) if (r.width > 0 && r.height > 0) probe(owner, r, 'text');
  }
  for (const el of scope.querySelectorAll(CONTROLS)) {
    const r = el.getBoundingClientRect();
    if (r.width > 0 && r.height > 0) probe(el, r, 'control');
  }
  return findings;
}

export async function checkOverlap(page) {
  return page.evaluate(inPage);
}

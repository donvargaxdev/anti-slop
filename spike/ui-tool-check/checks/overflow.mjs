// Rule 3: nothing overflows the viewport horizontally.
// Fails when the page's scroll width exceeds the viewport (even if the root
// hides it with overflow-x:hidden, since scrollWidth still counts the content),
// and when any element's box crosses the viewport's left or right edge, unless
// it sits inside a horizontal scroller (overflow-x auto or scroll). An element
// cut off by an overflow:hidden ancestor still crosses the edge, so it fails.

function inPage(tolerancePx) {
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
  const findings = [];
  const root = document.scrollingElement;
  if (root.scrollWidth > vw + tolerancePx) {
    findings.push({ rule: 'no-h-overflow', selector: 'html', message: `page scroll width ${root.scrollWidth} px exceeds viewport ${vw} px` });
  }
  const inScroller = (el) => {
    for (let n = el.parentElement; n && n !== document.body && n !== document.documentElement; n = n.parentElement) {
      const o = getComputedStyle(n).overflowX;
      if (o === 'auto' || o === 'scroll') return true;
    }
    return false;
  };
  const crosses = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width === 0 || r.height === 0) return false;
    const left = r.left + window.scrollX;
    const right = r.right + window.scrollX;
    return right > vw + tolerancePx || left < -tolerancePx;
  };
  for (const el of document.body.querySelectorAll('*')) {
    if (!crosses(el) || inScroller(el)) continue;
    if (el.parentElement !== document.body && crosses(el.parentElement)) continue; // report the outermost
    const r = el.getBoundingClientRect();
    findings.push({
      rule: 'no-h-overflow',
      selector: path(el),
      message: `box spans ${Math.round(r.left)}..${Math.round(r.right)} px, outside viewport 0..${vw} px`,
    });
  }
  return findings;
}

export async function checkOverflow(page, tolerancePx = 1) {
  return page.evaluate(inPage, tolerancePx);
}

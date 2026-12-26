export function escapeHTML(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

// Only pass markup assembled by the dashboard templates. Escape interpolated
// text and quoted attributes at their source. Use textContent for plain text.
export function renderMarkup(target, markup) {
  target.innerHTML = markup;
}

export function appendMarkup(target, markup) {
  if (!markup) return;
  const template = document.createElement('template');
  renderMarkup(template, markup);
  target.append(template.content);
}

// Keep the icon's path and the translated status label out of the HTML parser.
export function renderStatus(target, pathData, label, space = false) {
  const ns = 'http://www.w3.org/2000/svg';
  const icon = document.createElementNS(ns, 'svg');
  icon.setAttribute('class', 'status-icon');
  icon.setAttribute('viewBox', '0 0 24 24');
  icon.setAttribute('fill', 'none');
  icon.setAttribute('stroke', 'currentColor');
  icon.setAttribute('stroke-width', '2');
  const path = document.createElementNS(ns, 'path');
  path.setAttribute('d', pathData);
  icon.append(path);
  target.replaceChildren(icon, (space ? ' ' : '') + (label ?? ''));
}

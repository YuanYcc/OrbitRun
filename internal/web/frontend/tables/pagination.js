import { escapeHTML } from '../dom.js';

// ── Pagination Helper ──

export function renderPagination(table, page, totalPages) {
  if (totalPages <= 1) return '';
  const maxVisible = 7; // max page buttons (excluding prev/next)
  let pages = [];

  if (totalPages <= maxVisible) {
    for (let p = 1; p <= totalPages; p++) pages.push(p);
  } else {
    // Always show first, last, and a window around current
    const wing = 2;
    let start = Math.max(2, page - wing);
    let end = Math.min(totalPages - 1, page + wing);
    // Shift window if near edges
    if (start <= 2) end = Math.min(totalPages - 1, maxVisible - 2);
    if (end >= totalPages - 1) start = Math.max(2, totalPages - maxVisible + 3);

    pages.push(1);
    if (start > 2) pages.push('...');
    for (let p = start; p <= end; p++) pages.push(p);
    if (end < totalPages - 1) pages.push('...');
    pages.push(totalPages);
  }

  let html = `<button class="page-btn" ${page <= 1 ? 'disabled' : ''} data-table="${escapeHTML(table)}" data-page="${page - 1}">&laquo;</button>`;
  for (const p of pages) {
    if (p === '...') {
      html += `<span class="page-ellipsis">&hellip;</span>`;
    } else {
      html += `<button class="page-btn ${p === page ? 'active' : ''}" data-table="${escapeHTML(table)}" data-page="${p}">${p}</button>`;
    }
  }
  html += `<button class="page-btn" ${page >= totalPages ? 'disabled' : ''} data-table="${escapeHTML(table)}" data-page="${page + 1}">&raquo;</button>`;
  return html;
}

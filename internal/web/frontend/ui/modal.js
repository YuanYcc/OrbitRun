// Shared quota/settings modal open/close. Every .modal-overlay keys its
// visibility off the [hidden] attribute (style.css shows
// .modal-overlay:not([hidden])), so the attribute is the single source of truth:
// an opener that only adds a class leaves the overlay invisible. Opening moves
// focus to the close button and closing hands it back to the opener.
let detailModalReturnFocus = null;
// Auto-refresh rebuilds the card markup while a modal is open, which disconnects
// the opener; this selector finds its replacement by data-quota + data-provider.
let detailModalReturnSelector = '';

function detailModalOpenerSelector(el) {
  const quota = el.getAttribute('data-quota');
  if (quota === null) return '';
  const attr = (name, value) => `[${name}="${value.replace(/["\\]/g, '\\$&')}"]`;
  const provider = el.getAttribute('data-provider');
  return attr('data-quota', quota) + (provider === null ? ':not([data-provider])' : attr('data-provider', provider));
}

export function showDetailModal(modal) {
  if (!modal) return;
  // Re-opening an open modal (the settings modal re-renders itself this way)
  // must not steal focus from the control the user is on, but a re-render that
  // removed that control leaves focus outside the dialog, so pull it back in.
  if (!modal.hidden) {
    const closeBtn = modal.querySelector('.modal-close');
    if (closeBtn && !modal.contains(document.activeElement)) closeBtn.focus();
    return;
  }
  const active = document.activeElement;
  detailModalReturnFocus = active && active !== document.body && !modal.contains(active) ? active : null;
  detailModalReturnSelector = detailModalReturnFocus ? detailModalOpenerSelector(detailModalReturnFocus) : '';
  modal.hidden = false;
  const closeBtn = modal.querySelector('.modal-close');
  if (closeBtn) closeBtn.focus();
}

export function hideDetailModal(modal) {
  if (!modal || modal.hidden) return;
  modal.hidden = true;
  let returnTo = detailModalReturnFocus;
  const selector = detailModalReturnSelector;
  detailModalReturnFocus = null;
  detailModalReturnSelector = '';
  if (returnTo && !returnTo.isConnected) returnTo = selector ? document.querySelector(selector) : null;
  if (returnTo && typeof returnTo.focus === 'function') returnTo.focus();
}

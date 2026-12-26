// ── Lazy Loading via IntersectionObserver ──
export const _lazyLoaded = new Set();
export function lazyLoadOnVisible(selector, callback) {
  const el = document.querySelector(selector);
  if (!el) return;
  if (typeof IntersectionObserver === 'undefined') { callback(); return; }
  const observer = new IntersectionObserver((entries) => {
    entries.forEach(entry => {
      if (entry.isIntersecting && !_lazyLoaded.has(selector)) {
        _lazyLoaded.add(selector);
        observer.unobserve(entry.target);
        callback();
      }
    });
  }, { rootMargin: '200px' });
  observer.observe(el);
}

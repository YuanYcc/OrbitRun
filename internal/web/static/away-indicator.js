(() => {
  const badge = document.getElementById('desktop-away-indicator');
  if (!badge) return;
  let pending = false;
  function render(running) {
    badge.hidden = !running;
    document.documentElement.toggleAttribute('data-desktop-away-running', running);
  }
  async function refresh() {
    if (pending || document.hidden) return;
    pending = true;
    try {
      const response = await fetch(badge.dataset.statusUrl, {cache: 'no-store'});
      render(response.ok && (await response.json()).running === true);
    } catch {
      render(false);
    } finally {
      pending = false;
    }
  }
  document.addEventListener('visibilitychange', refresh);
  setInterval(refresh, 5000);
  void refresh();
})();

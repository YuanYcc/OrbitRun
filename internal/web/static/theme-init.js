// Theme initialization - runs synchronously to prevent flash of unstyled content.
// soundingline-theme holds the appearance panel. onwatch-theme remains the
// light/dark value the existing toggle writes.
(function() {
    const root = document.documentElement;
    // Deep-link first paint must select the same view as the deferred workspace router.
    if(typeof location!=='undefined'){const hash=location.hash.slice(1);const initial=['agents','quota','handoff','queue'].includes(hash)?hash:new URLSearchParams(location.search).has('provider')?'quota':'agents';root.dataset.orbitBootView=initial;}

    const prefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;
    let appearance = null;
    try {
        const profile = document.querySelector?.('meta[name=orbitrun-ui-appearance]');
        appearance = JSON.parse(profile?.content || localStorage.getItem('soundingline-theme') || 'null');
    } catch (e) {
        appearance = null;
    }
    const mode = appearance && appearance.mode ? appearance.mode : '';
    let saved;
    try { saved = localStorage.getItem('onwatch-theme'); } catch (e) {}
    let theme = saved || (prefersDark ? 'dark' : 'light');
    if (mode === 'light' || mode === 'dark') theme = mode;
    if (mode === 'system') theme = prefersDark ? 'dark' : 'light';
    root.setAttribute('data-theme', theme);
    if (!appearance) return;
    root.setAttribute('data-orbit-glass', appearance.blur>0 && appearance.glass<100 && appearance.perf!=='low' ? 'on' : 'off');
    if (appearance.perf === 'low') root.setAttribute('data-perf', 'low');
    if (appearance.motion === 'off') root.setAttribute('data-motion', 'off');
    const set = (name, value) => { if (value !== '' && value != null) root.style.setProperty(name, value); };
    set('--accent-teal', appearance.accent);
    if (!appearance.backgroundMode || appearance.backgroundMode === 'system' || appearance.backgroundMode === theme) set('--surface-page', appearance.background);
    if (appearance.glass != null) set('--glass', appearance.glass + '%');
    if (appearance.blur != null) set('--glass-blur', appearance.blur + 'px');
    if (appearance.font != null) set('--font-scale', String(appearance.font / 100));
    if (appearance.density != null) set('--density', String(appearance.density));
    if (appearance.radius != null) set('--radius-scale', String(appearance.radius));
})();

// Reserve the quota cards' height from the last visit before the first paint,
// so the chart and insights below them do not jump down when the cards
// arrive. The key must match quotaGridHeightKey() in the dashboard script.
(function() {
    try {
        const provider = new URLSearchParams(window.location.search).get('provider') || '';
        const key = 'onwatch-grid-h:' + provider + ':' + Math.round(window.innerWidth / 100);
        const height = parseInt(localStorage.getItem(key), 10);
        if (height > 0 && height < 4000) {
            document.documentElement.style.setProperty('--quota-grid-reserve', height + 'px');
        }
    } catch (e) {
        // Storage disabled: the cards simply take their space when they arrive.
    }
})();

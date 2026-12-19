// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  'use strict';
  var app = document.querySelector('.orbit-workspace');
  if (!app) return;
  var rail = app.querySelector('.workspace-nav');
  var toggle = app.querySelector('.workspace-toggle');
  var shade = app.querySelector('.workspace-shade');
  var narrow = matchMedia('(max-width: 800px)');
  function drawer(open, restore) {
    app.classList.toggle('workspace-menu-open', open);
    toggle.setAttribute('aria-expanded', String(open));
    shade.hidden = !open;
    rail.inert = narrow.matches && !open;
    if (open) (rail.querySelector('[aria-current="page"]') || rail.querySelector('a')).focus();
    else if (restore && narrow.matches) toggle.focus();
  }
  if (rail && toggle && shade) {
    toggle.addEventListener('click', function () { drawer(toggle.getAttribute('aria-expanded') !== 'true', true); });
    shade.addEventListener('click', function () { drawer(false, true); });
    document.addEventListener('keydown', function (ev) {
      if (!app.classList.contains('workspace-menu-open')) return;
      if (ev.key === 'Escape') { ev.preventDefault(); drawer(false, true); return; }
      if (ev.key !== 'Tab') return;
      var links = [toggle].concat(Array.from(rail.querySelectorAll('a,button')));
      var index = links.indexOf(document.activeElement);
      if (index < 0 || (ev.shiftKey && index === 0) || (!ev.shiftKey && index === links.length - 1)) {
        ev.preventDefault();
        links[ev.shiftKey ? links.length - 1 : 0].focus();
      }
    });
    narrow.addEventListener('change', function () { drawer(false, rail.contains(document.activeElement)); });
    drawer(false, false);
  }
  var nav = Array.from(app.querySelectorAll('[data-orbit-page]'));
  if (!nav.length) return;
  var views = nav.map(function (link) { return link.dataset.orbitPage; });
  function select(view) {
    app.dataset.orbitView = views.indexOf(view) >= 0 ? view : 'agents';
    if(document.documentElement)delete document.documentElement.dataset.orbitBootView;
    nav.forEach(function (link) {
      if (link.dataset.orbitPage === app.dataset.orbitView) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    });
    var api = app.querySelector('.workspace-api-link');
    if (api && view === 'quota' && new URLSearchParams(location.search).get('provider') === 'api-integrations') {
      api.setAttribute('aria-current', 'page');
      nav.find(function (link) { return link.dataset.orbitPage === 'quota'; }).removeAttribute('aria-current');
    } else if (api) api.removeAttribute('aria-current');
    var label = document.getElementById('scroll-top');
    var selected = app.querySelector('.workspace-nav [aria-current="page"] [data-i18n]');
    if (label && selected) {
      label.dataset.i18n = selected.dataset.i18n;
      label.textContent = selected.textContent;
    }
    if (view === 'quota' && window.OrbitPlatforms?.needsTabs()) {
      // The server renders this view and its per-provider account selectors.
      location.reload();
      return;
    }
    if (view === 'quota') window.dispatchEvent(new Event('resize'));
  }
  function locationView() {
    var hash = location.hash.slice(1);
    if (views.indexOf(hash) >= 0) return hash;
    return new URLSearchParams(location.search).has('provider') ? 'quota' : 'agents';
  }
  nav.forEach(function (link) {
    link.addEventListener('click', function () {
      var view = link.dataset.orbitPage;
      if (location.hash !== '#' + view) history.pushState(null, '', '#' + view);
      select(view);
      if (app.classList.contains('workspace-menu-open')) {
        drawer(false, false);
        document.getElementById('main-content').focus({preventScroll: true});
      }
      window.scrollTo(0, 0);
    });
  });
  window.addEventListener('popstate', function () { select(locationView()); });
  window.addEventListener('hashchange', function () { select(locationView()); });
  select(locationView());
})();

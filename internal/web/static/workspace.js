// SPDX-License-Identifier: AGPL-3.0-only
(function () {
  var app = document.querySelector('.orbit-workspace');
  if (!app) return;
  var nav = Array.from(app.querySelectorAll('[data-orbit-page]'));
  var views = nav.map(function (link) { return link.dataset.orbitPage; });
  function select(view) {
    app.dataset.orbitView = views.indexOf(view) >= 0 ? view : 'agents';
    nav.forEach(function (link) {
      if (link.dataset.orbitPage === app.dataset.orbitView) link.setAttribute('aria-current', 'page');
      else link.removeAttribute('aria-current');
    });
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
      window.scrollTo(0, 0);
      if (view === 'quota') window.dispatchEvent(new Event('resize'));
    });
  });
  window.addEventListener('popstate', function () { select(locationView()); });
  window.addEventListener('hashchange', function () { select(locationView()); });
  select(locationView());
})();

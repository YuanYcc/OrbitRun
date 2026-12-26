import { BASE_PATH, authFetch } from '../api/http.js';
import { renderMarkup } from '../dom.js';

export function setupPushNotifications() {
  var statusLabel = document.getElementById('push-status-label');
  var subscribeBtn = document.getElementById('push-subscribe-btn');
  var channelToggle = document.getElementById('channel-push');
  var testActions = document.getElementById('push-test-actions');
  var testBtn = document.getElementById('push-test-btn');
  var testResult = document.getElementById('push-test-result');

  if (!statusLabel) return;

  // Always collect diagnostics (most useful when push is NOT working)
  collectPushDiagnostics();

  // Check for HTTPS - required for Push API on mobile devices
  // Note: window.isSecureContext is true for localhost over HTTP, but Android Chrome
  // still requires actual HTTPS for push notifications to work reliably
  var isHttps = location.protocol === 'https:';
  if (!isHttps) {
    statusLabel.textContent = 'Push notifications require HTTPS';
    if (channelToggle) { channelToggle.disabled = true; }
    if (subscribeBtn) { subscribeBtn.disabled = true; subscribeBtn.hidden = true; }
    // Add warning message below status
    var warning = document.createElement('div');
    warning.className = 'push-http-warning';
    warning.textContent = 'Requires HTTPS connection. Push notifications are unavailable over HTTP.';
    warning.style.cssText = 'color: #dc2626; font-size: var(--text-caption); margin-top: 4px;';
    statusLabel.parentNode.appendChild(warning);
    return;
  }

  if (!('serviceWorker' in navigator) || !('PushManager' in window)) {
    statusLabel.textContent = 'Push notifications not supported in this browser';
    if (channelToggle) { channelToggle.disabled = true; }
    return;
  }

  // Register service worker
  navigator.serviceWorker.register(BASE_PATH + '/sw.js').then(function(reg) {
    return reg.pushManager.getSubscription();
  }).then(function(sub) {
    if (sub) {
      statusLabel.textContent = 'Subscribed - push notifications active';
      if (subscribeBtn) { subscribeBtn.hidden = true; }
      if (testActions) { testActions.hidden = false; }
    } else {
      statusLabel.textContent = 'Not subscribed - click Enable to subscribe';
      if (subscribeBtn) { subscribeBtn.hidden = false; }
    }
  }).catch(function() {
    statusLabel.textContent = 'Service worker registration failed';
  });

  // Subscribe button
  if (subscribeBtn) {
    subscribeBtn.addEventListener('click', async function() {
      subscribeBtn.disabled = true;
      subscribeBtn.textContent = 'Enabling...';
      try {
        var vapidResp = await authFetch('/api/push/vapid');
        if (!vapidResp.ok) throw new Error('Failed to get VAPID key');
        var vapidData = await vapidResp.json();
        var applicationServerKey = urlBase64ToUint8Array(vapidData.public_key);

        var reg = await navigator.serviceWorker.ready;
        var sub = await reg.pushManager.subscribe({
          userVisibleOnly: true,
          applicationServerKey: applicationServerKey
        });

        var subJSON = sub.toJSON();
        var saveResp = await authFetch('/api/push/subscribe', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            endpoint: subJSON.endpoint,
            keys: { p256dh: subJSON.keys.p256dh, auth: subJSON.keys.auth }
          })
        });
        if (!saveResp.ok) throw new Error('Failed to save subscription');

        statusLabel.textContent = 'Subscribed - push notifications active';
        subscribeBtn.hidden = true;
        if (testActions) testActions.hidden = false;
        if (channelToggle) channelToggle.checked = true;
      } catch (e) {
        statusLabel.textContent = 'Failed: ' + (e.message || 'unknown error');
      } finally {
        subscribeBtn.disabled = false;
        renderMarkup(subscribeBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9M13.73 21a2 2 0 0 1-3.46 0"/></svg> Enable');
      }
    });
  }

  // Unsubscribe when push toggle is turned off
  if (channelToggle) {
    channelToggle.addEventListener('change', async function() {
      if (!channelToggle.checked) {
        try {
          var reg = await navigator.serviceWorker.ready;
          var sub = await reg.pushManager.getSubscription();
          if (sub) {
            var endpoint = sub.endpoint;
            await sub.unsubscribe();
            await authFetch('/api/push/subscribe', {
              method: 'DELETE',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ endpoint: endpoint })
            });
          }
          statusLabel.textContent = 'Not subscribed - click Enable to subscribe';
          if (subscribeBtn) subscribeBtn.hidden = false;
          if (testActions) testActions.hidden = true;
        } catch (e) {
          statusLabel.textContent = 'Failed to unsubscribe';
          channelToggle.checked = true;
        }
      }
    });
  }

  // Test push button
  if (testBtn) {
    testBtn.addEventListener('click', async function() {
      testBtn.disabled = true;
      testBtn.textContent = 'Sending...';
      if (testResult) { testResult.textContent = ''; testResult.className = 'settings-test-result'; }

      try {
        var resp = await authFetch('/api/push/test', { method: 'POST' });
        var data = await resp.json();
        if (testResult) {
          testResult.textContent = data.message || (data.success ? 'Test push sent.' : 'Test failed.');
          testResult.className = 'settings-test-result ' + (data.success ? 'success' : 'error');
        }
      } catch (e) {
        if (testResult) {
          testResult.textContent = 'Network error.';
          testResult.className = 'settings-test-result error';
        }
      } finally {
        testBtn.disabled = false;
        renderMarkup(testBtn, '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9M13.73 21a2 2 0 0 1-3.46 0"/></svg> Send Test Push');
      }
    });
  }

}

async function collectPushDiagnostics() {
  var diagEl = document.getElementById('push-diagnostics');
  if (!diagEl) return;

  var lines = [];
  lines.push('Protocol: ' + location.protocol);
  lines.push('Secure context: ' + (window.isSecureContext ? 'Yes' : 'No'));
  lines.push('Service Worker support: ' + ('serviceWorker' in navigator ? 'Yes' : 'No'));
  lines.push('PushManager support: ' + ('PushManager' in window ? 'Yes' : 'No'));
  lines.push('Notification support: ' + ('Notification' in window ? 'Yes' : 'No'));

  if ('Notification' in window) {
    lines.push('Notification permission: ' + Notification.permission);
  }

  lines.push('User agent: ' + navigator.userAgent);

  // Check Safari
  var isSafari = /^((?!chrome|android).)*safari/i.test(navigator.userAgent);
  if (isSafari) {
    var match = navigator.userAgent.match(/Version\/(\d+\.\d+)/);
    lines.push('Safari version: ' + (match ? match[1] : 'unknown'));
  }

  // Check VAPID key availability
  try {
    var resp = await authFetch('/api/push/vapid');
    if (resp.ok) {
      var data = await resp.json();
      lines.push('VAPID key: ' + (data.public_key ? 'Available (' + data.public_key.substring(0, 12) + '...)' : 'Missing'));
    } else {
      lines.push('VAPID key: Unavailable (HTTP ' + resp.status + ')');
    }
  } catch (e) {
    lines.push('VAPID key: Error fetching');
  }

  // Check service worker registration & subscription
  if ('serviceWorker' in navigator) {
    try {
      var reg = await navigator.serviceWorker.getRegistration(BASE_PATH + '/sw.js');
      if (reg) {
        lines.push('SW registered: Yes (scope: ' + reg.scope + ')');
        lines.push('SW state: ' + (reg.active ? 'active' : reg.installing ? 'installing' : reg.waiting ? 'waiting' : 'none'));
        var sub = await reg.pushManager.getSubscription();
        lines.push('Push subscription: ' + (sub ? 'Active' : 'None'));
      } else {
        lines.push('SW registered: No');
      }
    } catch (e) {
      lines.push('SW check error: ' + e.message);
    }
  }

  diagEl.textContent = lines.join('\n');
  const section = document.getElementById('push-diagnostics-section');
  if (section) section.hidden = false;
}

function urlBase64ToUint8Array(base64String) {
  var padding = '='.repeat((4 - base64String.length % 4) % 4);
  var base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
  var rawData = atob(base64);
  var outputArray = new Uint8Array(rawData.length);
  for (var i = 0; i < rawData.length; ++i) {
    outputArray[i] = rawData.charCodeAt(i);
  }
  return outputArray;
}

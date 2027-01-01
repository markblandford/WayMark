// History's "Sync this browser now", shown after a restore when this browser
// has the WayMark extension (specs/tree-history). The extension's content
// script (extension/src/page.ts) marks the page and answers one request:
//   page -> { waymark: 'sync-request' }
//   page <- { waymark: 'sync-result', status, reason?, message? }
(() => {
  const button = document.getElementById('sync-browser');
  const result = document.getElementById('sync-browser-result');
  if (!button || !result) return;

  const outcome = (r) => {
    switch (r.status) {
      case 'ok': return 'This browser now has the restored bookmarks.';
      case 'choice': return 'This browser has changes of its own. Open the WayMark extension to choose which bookmarks to keep.';
      case 'key-rejected': return "The extension's device key wasn't accepted. Open its options to fix it.";
      default: return r.message || "The sync didn't complete. Try Sync now in the extension.";
    }
  };

  let timer;
  const finish = (text) => {
    clearTimeout(timer);
    result.textContent = text;
    button.disabled = false;
  };

  window.addEventListener('message', (e) => {
    if (e.source !== window || e.origin !== location.origin) return;
    if (!e.data || e.data.waymark !== 'sync-result') return;
    finish(outcome(e.data));
  });

  button.addEventListener('click', () => {
    button.disabled = true;
    result.textContent = 'Syncing this browser…';
    timer = setTimeout(() => finish("The extension didn't answer. Try Sync now in the extension."), 30000);
    window.postMessage({ waymark: 'sync-request' }, location.origin);
  });

  const show = () => { button.hidden = false; };
  if (document.documentElement.dataset.waymarkExtension === '1') show();
  else document.addEventListener('waymark-extension', show, { once: true });
})();

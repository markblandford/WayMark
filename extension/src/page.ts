// Content script for WayMark's own pages, registered by the background for
// the configured server only (browser.ts, registerPageScript). It is a plain
// script, not a module: no imports or exports, nothing global.
//
// It asks the background whether this page is the configured server (match
// patterns ignore ports, so the background checks the exact origin). If so,
// it marks the page as having the extension, and passes one request from the
// page to the extension: { waymark: 'sync-request' }. The answer goes back as
// { waymark: 'sync-result', status, reason?, message? } (specs/bookmark-sync).
(() => {
  type Reply = { ok?: boolean; status?: string; reason?: string; message?: string; error?: string };
  const ask = (msg: { type: 'page-hello' | 'sync-now' }) => chrome.runtime.sendMessage(msg) as Promise<Reply | undefined>;
  const answer = (r: Reply | undefined) => {
    window.postMessage({
      waymark: 'sync-result',
      status: r?.status ?? 'error',
      ...(r?.reason && { reason: r.reason }),
      ...(r?.message && { message: r.message }),
    }, location.origin);
  };
  void ask({ type: 'page-hello' }).then((hello) => {
    if (hello?.ok !== true) return; // not the configured server
    document.documentElement.dataset.waymarkExtension = '1';
    document.dispatchEvent(new Event('waymark-extension'));
    window.addEventListener('message', (e: MessageEvent) => {
      if (e.source !== window || e.origin !== location.origin) return;
      const d = e.data as Record<string, unknown> | null;
      if (!d || typeof d !== 'object' || d.waymark !== 'sync-request' || Object.keys(d).length !== 1) return;
      ask({ type: 'sync-now' }).then(answer, () => answer(undefined));
    });
  }, () => {});
})();

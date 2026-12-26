// Flutter renders with OffscreenCanvas. If its context-loss handler throws,
// the application can remain blank until the page is reloaded.
(() => {
  const Canvas = window.OffscreenCanvas;
  if (!Canvas || !Canvas.prototype.addEventListener) return;

  const addListener = Canvas.prototype.addEventListener;
  const observed = new WeakSet();
  let lastContextLoss = 0;
  let recoveryScheduled = false;
  const storageKey = 'webgl-recovery-last-reload';
  const cooldownMs = 5 * 60 * 1000;

  Canvas.prototype.addEventListener = function (type, listener, options) {
    if (type === 'webglcontextlost' && !observed.has(this)) {
      observed.add(this);
      addListener.call(this, type, () => { lastContextLoss = Date.now(); });
    }
    return addListener.call(this, type, listener, options);
  };

  function showRecoveryMessage() {
    if (!document.body || document.getElementById('webgl-recovery')) return;
    const box = document.createElement('div');
    box.id = 'webgl-recovery';
    box.setAttribute('style', 'position:fixed;inset:0;z-index:2147483647;display:flex;align-items:center;justify-content:center;background:#fff;color:#17324a;font:16px sans-serif;text-align:center');
    const content = document.createElement('div');
    const message = document.createElement('p');
    message.textContent = '畫面顯示發生問題，請重新載入。';
    const button = document.createElement('button');
    button.textContent = '重新載入';
    button.onclick = () => window.location.reload();
    content.append(message, button);
    box.append(content);
    document.body.append(box);
  }

  window.addEventListener('error', (event) => {
    const now = Date.now();
    const source = `${event.filename || ''} ${event.error?.stack || ''}`;
    if (!lastContextLoss || now - lastContextLoss > 2000 ||
        !source.includes('main.dart.js') || recoveryScheduled) return;
    recoveryScheduled = true;
    let lastReload;
    try {
      lastReload = Number(window.sessionStorage.getItem(storageKey) || 0);
      if (!lastReload || now - lastReload >= cooldownMs) {
        window.sessionStorage.setItem(storageKey, String(now));
        window.location.reload();
        return;
      }
    } catch (_) {
      // If storage is unavailable, avoid an uncontrolled reload loop.
    }
    showRecoveryMessage();
  });
})();

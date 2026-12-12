import { useEffect, useState } from 'react';
import { api } from './api';

const supported = 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

function keyBytes(base64url: string) {
  const base64 = base64url.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(base64url.length / 4) * 4, '=');
  return Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
}

export function PushSettings() {
  const [subscription, setSubscription] = useState<PushSubscription | null>(null);
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!supported) return;
    navigator.serviceWorker.ready.then((r) => r.pushManager.getSubscription()).then((s) => {
      setSubscription(s);
      // Re-register on each visit in case the server lost or dropped it.
      if (s) api('/api/push/subscribe', s.toJSON()).catch(() => {});
    });
  }, []);

  const run = (action: () => Promise<string>) => async () => {
    setBusy(true); setMessage('');
    try { setMessage(await action()); }
    catch (e) { setMessage((e as Error).message); }
    finally { setBusy(false); }
  };

  const enable = run(async () => {
    if ((await Notification.requestPermission()) !== 'granted') {
      return 'Notifications are blocked. Allow them for this app in your phone settings, then try again.';
    }
    const { key } = await api<{ key: string }>('/api/push/key');
    const registration = await navigator.serviceWorker.ready;
    const next = await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) });
    await api('/api/push/subscribe', next.toJSON());
    setSubscription(next);
    return 'Notifications are on.';
  });

  const test = run(async () => {
    await api('/api/push/test', { endpoint: subscription!.endpoint });
    return 'Test sent. It should arrive within a few seconds.';
  });

  const disable = run(async () => {
    await api('/api/push/unsubscribe', { endpoint: subscription!.endpoint });
    await subscription!.unsubscribe();
    setSubscription(null);
    return 'Notifications are off.';
  });

  return (
    <section aria-labelledby="push-title">
      <h3 id="push-title">This device</h3>
      {!supported ? (
        <p>This browser cannot show notifications here. On iPhone, open the share menu, choose “Add to Home Screen”,
          then open the app from your home screen. The app also needs an HTTPS address.</p>
      ) : subscription ? (
        <>
          <p>This device is notified when a new edition arrives.</p>
          <button className="primary" disabled={busy} onClick={test}>Send a test</button>
          <button className="plain" disabled={busy} onClick={disable}>Turn off notifications</button>
        </>
      ) : (
        <>
          <p>Get a notification on this device when a new edition arrives.</p>
          <button className="primary" disabled={busy} onClick={enable}>Turn on notifications</button>
        </>
      )}
      <p role="status">{message}</p>
    </section>
  );
}

/** Stops notifications for this browser, e.g. before someone else signs in on it. */
export async function forgetThisDevice(): Promise<void> {
  if (!supported) return;
  const registration = await navigator.serviceWorker.getRegistration();
  const subscription = await registration?.pushManager.getSubscription();
  if (!subscription) return;
  await api('/api/push/unsubscribe', { endpoint: subscription.endpoint });
  await subscription.unsubscribe();
}

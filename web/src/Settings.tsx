import { useEffect, useState } from 'react';
import { api, type Me, type Policy } from './api';
import { PushSettings, forgetThisDevice } from './Notifications';
import { Tutorial } from './Tutorial';

function useAction() {
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const run = async (action: () => Promise<string | void>) => {
    setBusy(true); setMessage('');
    try { setMessage((await action()) || ''); }
    catch (e) { setMessage((e as Error).message); }
    finally { setBusy(false); }
  };
  return { message, busy, run };
}

const Switch = ({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) => (
  <label className="switch">
    <span>{label}</span>
    <input type="checkbox" role="switch" checked={checked} onChange={(e) => onChange(e.target.checked)} />
  </label>
);

function Alerts({ me, onChange }: { me: Me; onChange: (me: Me) => void }) {
  const [policy, setPolicy] = useState<Policy>(me.policy);
  const [known, setKnown] = useState<string[]>([]);
  const [extra, setExtra] = useState('');
  const save = useAction();
  const test = useAction();
  const set = (change: Partial<Policy>) => setPolicy((p) => ({ ...p, ...change }));
  useEffect(() => { api<string[]>('/api/subjects').then(setKnown, () => {}); }, []);

  const subjects = [...new Set([...known, ...policy.subjects])];
  const toggle = (s: string) => set({
    subjects: policy.subjects.includes(s) ? policy.subjects.filter((x) => x !== s) : [...policy.subjects, s],
  });
  const add = () => { if (extra.trim() && !policy.subjects.includes(extra.trim())) toggle(extra.trim()); setExtra(''); };

  return (
    <section aria-labelledby="alerts-title">
      <h3 id="alerts-title">What to alert me about</h3>
      <form onSubmit={(e) => {
        e.preventDefault();
        void save.run(async () => {
          const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone;
          const { policy: saved } = await api<{ policy: Policy }>('/api/me/policy', { ...policy, timezone });
          setPolicy(saved);
          onChange({ ...me, policy: saved });
          return 'Saved.';
        });
      }}>
        <Switch label="Phone notifications" checked={policy.push} onChange={(push) => set({ push })} />
        {me.emailAvailable && <Switch label={`Email to ${me.email}`} checked={policy.email} onChange={(email) => set({ email })} />}

        <fieldset>
          <legend>Subjects {policy.subjects.length === 0 && <span className="quiet">(all)</span>}</legend>
          <div className="chips wrap">
            {subjects.map((s) => (
              <button type="button" key={s} aria-pressed={policy.subjects.includes(s)} onClick={() => toggle(s)}>{s}</button>
            ))}
          </div>
          <div className="inline">
            <input value={extra} maxLength={40} placeholder="Add a subject" aria-label="Add a subject"
              onChange={(e) => setExtra(e.target.value)} />
            <button type="button" className="plain" onClick={add}>Add</button>
          </div>
        </fieldset>

        <label>Minimum severity
          <select value={policy.minSeverity ?? ''} onChange={(e) => set({ minSeverity: e.target.value || null })}>
            <option value="">Every story</option>
            <option value="low">Rated security issues: low and above</option>
            <option value="medium">Medium and above</option>
            <option value="high">High and critical only</option>
            <option value="critical">Critical only</option>
          </select>
        </label>

        <fieldset>
          <legend>Quiet hours</legend>
          <div className="inline">
            <label>From<input type="time" value={policy.quietStart ?? ''} onChange={(e) => set({ quietStart: e.target.value || null })} /></label>
            <label>To<input type="time" value={policy.quietEnd ?? ''} onChange={(e) => set({ quietEnd: e.target.value || null })} /></label>
          </div>
          <p className="quiet">Alerts that arrive in this window are sent when it ends.</p>
        </fieldset>

        <button className="primary" disabled={save.busy}>Save alert settings</button>
        <p role="status">{save.message}</p>
      </form>
      {me.emailAvailable && (
        <>
          <button className="plain" disabled={test.busy} onClick={() => void test.run(async () => {
            await api('/api/me/test-email', {});
            return 'Test email sent.';
          })}>Send a test email</button>
          <p role="status">{test.message}</p>
        </>
      )}
    </section>
  );
}

function Publishing({ me }: { me: Me }) {
  const [password, setPassword] = useState('');
  const [token, setToken] = useState('');
  const { message, busy, run } = useAction();
  const copy = (text: string) => () => void run(() => navigator.clipboard.writeText(text).then(() => 'Copied.'));
  return (
    <section aria-labelledby="publish-title">
      <h3 id="publish-title">Connect your assistant</h3>
      <p>Your assistant posts your newspaper to this address, using your token.</p>
      <code className="secret">{me.endpoint}</code>
      <button className="plain" onClick={copy(me.endpoint)}>Copy address</button>
      {token ? (
        <>
          <p>Copy this token now: it is not shown again.</p>
          <code className="secret">{token}</code>
          <button className="plain" onClick={copy(token)}>Copy token</button>
        </>
      ) : (
        <form onSubmit={(e) => {
          e.preventDefault();
          void run(async () => { setToken((await api<{ token: string }>('/api/me/token', { password })).token); setPassword(''); });
        }}>
          <label>Your password
            <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          <button className="primary" disabled={busy}>Create a new token</button>
          <p className="quiet">Valid for 180 days. It replaces your previous token.</p>
        </form>
      )}
      <p role="status">{message}</p>
      <details>
        <summary>How to set up your assistant</summary>
        <Tutorial endpoint={me.endpoint} />
      </details>
    </section>
  );
}

function Account({ me, onSignedOut }: { me: Me; onSignedOut: () => void }) {
  const [password, setPassword] = useState('');
  const { message, busy, run } = useAction();
  return (
    <section aria-labelledby="account-title">
      <h3 id="account-title">Account</h3>
      <p>{me.username}, {me.email}</p>
      <button className="primary" disabled={busy} onClick={() => void run(async () => {
        await forgetThisDevice();
        await api('/api/auth/logout', {});
        onSignedOut();
      })}>Sign out</button>
      <details>
        <summary>Delete my account</summary>
        <p>This removes your account and all your editions. It cannot be undone.</p>
        <form onSubmit={(e) => {
          e.preventDefault();
          void run(async () => { await api('/api/me/delete', { password }); onSignedOut(); });
        }}>
          <label>Your password
            <input type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
          </label>
          <button className="danger" disabled={busy}>Delete my account and editions</button>
        </form>
      </details>
      <p role="alert" className="warning">{message}</p>
    </section>
  );
}

export function Settings({ me, onChange, onSignedOut }: { me: Me; onChange: (me: Me) => void; onSignedOut: () => void }) {
  return (
    <main className="form-page">
      <h2>Settings</h2>
      <PushSettings />
      <Alerts me={me} onChange={onChange} />
      <Publishing me={me} />
      <Account me={me} onSignedOut={onSignedOut} />
    </main>
  );
}

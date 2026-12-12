import { useEffect, useState, type FormEvent } from 'react';
import { api, type Me } from './api';
import { Link, navigate } from './router';

interface Config { signup: boolean; domains: string[] }

function useSubmit(action: (data: Record<string, string>) => Promise<string | void>) {
  const [message, setMessage] = useState('');
  const [busy, setBusy] = useState(false);
  const onSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = Object.fromEntries(new FormData(event.currentTarget)) as Record<string, string>;
    setBusy(true); setMessage('');
    try { setMessage((await action(data)) || ''); }
    catch (e) { setMessage((e as Error).message); }
    finally { setBusy(false); }
  };
  return { message, busy, onSubmit };
}

const Email = () => <label>Email<input name="email" type="email" autoComplete="email" required /></label>;
const Password = ({ fresh }: { fresh?: boolean }) => (
  <label>Password{fresh && ' (12 characters or more)'}
    <input name="password" type="password" required minLength={fresh ? 12 : 1} maxLength={200}
      autoComplete={fresh ? 'new-password' : 'current-password'} />
  </label>
);

export function Auth({ path, onSignedIn }: { path: string; onSignedIn: (me: Me) => void }) {
  const [config, setConfig] = useState<Config | null>(null);
  useEffect(() => { api<Config>('/api/auth/config').then(setConfig, () => {}); }, []);

  const signedIn = (me: Me) => { onSignedIn(me); navigate(path === '/confirm' || path === '/signup' ? '/' : location.pathname); };
  const login = useSubmit(async (d) => signedIn(await api<Me>('/api/auth/login', d)));
  const confirm = useSubmit(async (d) => signedIn(await api<Me>('/api/auth/confirm', { ...d, token: location.hash.slice(1) })));
  const signup = useSubmit(async (d) => {
    await api('/api/auth/signup', d);
    return 'Check your inbox and open the confirmation link. No email? You may already have an account.';
  });

  if (path === '/confirm') {
    return (
      <main className="form-page">
        <h2>Confirm your account</h2>
        <p>Enter the password you chose when you signed up.</p>
        <form onSubmit={confirm.onSubmit}>
          <Password />
          <button className="primary" disabled={confirm.busy}>Confirm my account</button>
          <p role="alert" className="warning">{confirm.message}</p>
        </form>
      </main>
    );
  }
  if (path === '/signup') {
    const domains = config?.domains.filter((d) => d !== '*') ?? [];
    return (
      <main className="form-page">
        <h2>Create your newspaper</h2>
        {config && !config.signup ? <p>Signup is closed. Ask the administrator for an account.</p> : (
          <form onSubmit={signup.onSubmit}>
            <label>Username<input name="username" autoComplete="username" required maxLength={40} /></label>
            <Email />
            {domains.length > 0 && <p className="quiet">Use an address at {domains.join(' or ')}.</p>}
            <Password fresh />
            <button className="primary" disabled={signup.busy}>Create account</button>
            <p role="status">{signup.message}</p>
          </form>
        )}
        <p><Link to="/">I already have an account</Link></p>
      </main>
    );
  }
  return (
    <main className="form-page">
      <h2>Sign in</h2>
      <form onSubmit={login.onSubmit}>
        <Email />
        <Password />
        <button className="primary" disabled={login.busy}>Sign in</button>
        <p role="alert" className="warning">{login.message}</p>
      </form>
      {config?.signup && <p><Link to="/signup">Create an account</Link></p>}
    </main>
  );
}

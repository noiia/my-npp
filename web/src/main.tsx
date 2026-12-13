import { StrictMode, useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import '@fontsource-variable/bricolage-grotesque';
import '@fontsource-variable/source-serif-4';
import './style.css';
import { api, type Me } from './api';
import { Auth } from './Auth';
import { EditionView } from './EditionView';
import { Home } from './Home';
import { Link, navigate, useLocation } from './router';
import { Settings } from './Settings';
import { TutorialDialog } from './Tutorial';

function App() {
  const { path, search } = useLocation();
  // undefined: still asking; null: signed out.
  const [me, setMe] = useState<Me | null | undefined>(undefined);
  const date = path.match(/^\/e\/(\d{4}-\d{2}-\d{2})$/)?.[1];

  const signedOut = () => {
    void window.caches?.delete('data-v2');
    setMe(null);
  };
  useEffect(() => {
    addEventListener('signed-out', signedOut);
    api<Me>('/api/me').then(setMe, () => setMe(null));
    return () => removeEventListener('signed-out', signedOut);
  }, []);

  return (
    <>
      <header className="masthead">
        <h1><Link to="/">{me && path !== '/' ? '‹ All editions' : 'Morning Edition'}</Link></h1>
        {me && path !== '/settings' && (
          <Link className="settings-button" to="/settings">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5" />
            </svg>
            <span>Settings</span>
          </Link>
        )}
      </header>
      {me === undefined ? null
        : me === null || path === '/confirm' ? <Auth path={path} onSignedIn={setMe} />
        : path === '/settings' ? <Settings me={me} onChange={setMe} onSignedOut={() => { signedOut(); navigate('/'); }} />
        : date ? <EditionView date={date} />
        : <Home search={search} />}
      {me && path !== '/confirm' && <TutorialDialog me={me} />}
    </>
  );
}

if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js');

createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);

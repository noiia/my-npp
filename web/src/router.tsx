import { useEffect, useState, type ReactNode } from 'react';

const changed = () => window.dispatchEvent(new Event('route'));

export function navigate(to: string) {
  history.pushState(null, '', to);
  changed();
  window.scrollTo(0, 0);
}

export function replaceQuery(params: URLSearchParams) {
  const query = params.toString();
  history.replaceState(null, '', query ? `?${query}` : location.pathname);
  changed();
}

export function useLocation() {
  const read = () => ({ path: location.pathname, search: location.search });
  const [current, setCurrent] = useState(read);
  useEffect(() => {
    const update = () => setCurrent(read());
    const fromWorker = (e: MessageEvent) => { if (e.data?.type === 'open') navigate(e.data.url); };
    addEventListener('route', update);
    addEventListener('popstate', update);
    navigator.serviceWorker?.addEventListener('message', fromWorker);
    return () => {
      removeEventListener('route', update);
      removeEventListener('popstate', update);
      navigator.serviceWorker?.removeEventListener('message', fromWorker);
    };
  }, []);
  return current;
}

export function Link({ to, className, children }: { to: string; className?: string; children: ReactNode }) {
  return (
    <a href={to} className={className} onClick={(e) => {
      if (e.metaKey || e.ctrlKey || e.shiftKey) return;
      e.preventDefault();
      navigate(to);
    }}>{children}</a>
  );
}

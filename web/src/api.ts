export interface Headline { title: string; subject: string; severity: string | null }
export interface Match { title: string; subject: string; snippet: string }
export interface Summary {
  date: string; title: string; intro: string; expiresAt: string; itemCount: number;
  subjects: string[]; headlines: Headline[]; matches: Match[];
}
export interface Source {
  url: string; title: string; quote: string; site: string | null; description: string | null;
  status: 'pending' | 'found' | 'not_found' | 'unreachable' | 'no_quote';
}
export interface Item {
  id: number; topic: string; section: string; subject: string; title: string; body: string;
  severity: string | null; unsupported: string[] | null;
  previous: { date: string; title: string; body: string } | null; sources: Source[];
}
export interface Edition { date: string; title: string; intro: string; expiresAt: string; items: Item[] }

export async function api<T>(path: string, body?: unknown): Promise<T> {
  const response = await fetch(path, body === undefined ? undefined : {
    method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body),
  }).catch(() => { throw new Error('Cannot reach the server. Check your VPN or Wi-Fi, then try again.'); });
  const data = await response.json().catch(() => null);
  if (response.status === 401 && !path.startsWith('/api/auth/')) dispatchEvent(new Event('signed-out'));
  if (!response.ok || data === null) throw new Error(data?.error ?? `The server answered ${response.status}.`);
  return data as T;
}

export interface Policy {
  push: boolean; email: boolean; subjects: string[]; minSeverity: string | null;
  quietStart: string | null; quietEnd: string | null; timezone: string;
}
export interface Me { username: string; email: string; endpoint: string; emailAvailable: boolean; policy: Policy }

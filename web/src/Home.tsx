import { useEffect, useState } from 'react';
import { api, type Summary } from './api';
import { fullDate, longDate, shortDate } from './dates';
import { Link, replaceQuery } from './router';

function Snippet({ text }: { text: string }) {
  return <>{text.split(/[\u0002\u0003]/).map((part, i) => (i % 2 ? <mark key={i}>{part}</mark> : part))}</>;
}

export function Home({ search }: { search: string }) {
  const params = new URLSearchParams(search);
  const q = params.get('q') ?? '';
  const date = params.get('date') ?? '';
  const subject = params.get('subject') ?? '';
  const searching = Boolean(q || date || subject);

  const [editions, setEditions] = useState<Summary[] | null>(null);
  const [subjects, setSubjects] = useState<string[]>([]);
  const [error, setError] = useState('');

  const set = (key: string, value: string) => {
    const next = new URLSearchParams(search);
    if (value) next.set(key, value); else next.delete(key);
    replaceQuery(next);
  };

  useEffect(() => { api<string[]>('/api/subjects').then(setSubjects, () => {}); }, []);
  useEffect(() => {
    let live = true;
    const timer = setTimeout(() => {
      api<Summary[]>(`/api/editions${search}`).then(
        (data) => { if (live) { setEditions(data); setError(''); } },
        (e) => { if (live) setError(e.message); },
      );
    }, q ? 250 : 0);
    return () => { live = false; clearTimeout(timer); };
  }, [search, q]);

  const [lead, ...older] = editions ?? [];
  const rows = searching ? editions ?? [] : older;

  return (
    <main>
      <form className="search" role="search" onSubmit={(e) => e.preventDefault()}>
        <input type="search" value={q} onChange={(e) => set('q', e.target.value)}
          placeholder="Search titles, text, subjects" aria-label="Search titles, text and subjects" />
        <label className="date">
          <span>{date ? fullDate(date) : 'Any date'}</span>
          <input type="date" value={date} onChange={(e) => set('date', e.target.value)} aria-label="Edition date" />
        </label>
        {date && <button type="button" className="plain" onClick={() => set('date', '')}>Clear date</button>}
      </form>
      {subjects.length > 0 && (
        <div className="chips" role="group" aria-label="Filter by subject">
          {subjects.map((s) => (
            <button key={s} aria-pressed={s === subject} onClick={() => set('subject', s === subject ? '' : s)}>{s}</button>
          ))}
        </div>
      )}

      {error && <p className="warning" role="alert">{error}</p>}
      {editions?.length === 0 && (
        <p className="empty">{searching
          ? 'No edition matches. Try fewer words or clear a filter.'
          : 'No edition yet. The first one appears here as soon as Claude publishes it.'}</p>
      )}

      {!searching && lead && (
        <Link className="lead" to={`/e/${lead.date}`}>
          <p className="lead-date">{longDate(lead.date)}</p>
          <h2>{lead.title}</h2>
          <ul>{lead.headlines.map((h) => (
            <li key={h.title}>
              <span className={`dot ${h.severity ?? ''}`} aria-hidden="true" />
              {h.title}
            </li>
          ))}</ul>
          <p className="more">Read all {lead.itemCount} stories</p>
        </Link>
      )}

      {rows.length > 0 && (
        <section aria-label={searching ? 'Search results' : 'Earlier editions'}>
          <h3 className="list-title">{searching ? `${rows.length} found` : 'Earlier editions'}</h3>
          {rows.map((e) => (
            <Link className="row" to={`/e/${e.date}`} key={e.date}>
              <time dateTime={e.date}>{shortDate(e.date)}</time>
              <div>
                <h4>{e.title}</h4>
                {e.matches.length ? e.matches.map((m) => (
                  <p key={m.title}><strong>{m.title}</strong><br /><Snippet text={m.snippet} /></p>
                )) : <p>{e.subjects.join(', ')}</p>}
              </div>
            </Link>
          ))}
        </section>
      )}
    </main>
  );
}

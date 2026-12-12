import { useEffect, useState } from 'react';
import { api, type Edition, type Item } from './api';
import { fullDate, longDate, shortDate } from './dates';
import { diffWords, plainText } from './diff';
import { Markdown } from './Markdown';
import { Link } from './router';
import { Sources } from './Sources';

const SECTIONS = [
  ['front', 'Front page'], ['security', 'Security alerts'], ['devops', 'DevOps and development'],
  ['stack', 'My stack'], ['actions', 'Action items'],
] as const;

function Changes({ item }: { item: Item }) {
  const before = item.previous!;
  return (
    <details className="changes">
      <summary>What changed since {shortDate(before.date)}</summary>
      <p className="diff">
        {diffWords(plainText(before.body), plainText(item.body)).map((part, i) =>
          part.kind === 'added' ? <ins key={i}>{part.text}</ins>
            : part.kind === 'removed' ? <del key={i}>{part.text}</del> : part.text)}
      </p>
      <p><Link to={`/e/${before.date}`}>Open the {shortDate(before.date)} edition</Link></p>
    </details>
  );
}

export function EditionView({ date }: { date: string }) {
  const [edition, setEdition] = useState<Edition | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>;
    let tries = 0;
    const load = () => api<Edition>(`/api/editions/${date}`).then((data) => {
      setEdition(data);
      const pending = data.items.some((i) => i.sources.some((s) => s.status === 'pending'));
      if (pending && tries++ < 10) timer = setTimeout(load, 4000);
    }, (e) => setError(e.message));
    setEdition(null); setError(''); load();
    return () => clearTimeout(timer);
  }, [date]);

  if (error) return <main><p className="warning" role="alert">{error}</p><Link to="/">Back to all editions</Link></main>;
  if (!edition) return <main><p className="quiet">Opening the {shortDate(date)} edition…</p></main>;

  return (
    <main>
      <header className="edition-head">
        <p className="lead-date">{longDate(edition.date)}</p>
        <h2>{edition.title}</h2>
        {edition.intro && <Markdown text={edition.intro} />}
      </header>
      {SECTIONS.map(([key, label]) => {
        const items = edition.items.filter((i) => i.section === key);
        return items.length === 0 ? null : (
          <section key={key} className={`section ${key}`}>
            <h3 className="section-title">{label}</h3>
            {items.map((item) => (
              <article className="item" key={item.id}>
                <h4>{item.title}</h4>
                <p className="tags">
                  <span>{item.subject}</span>
                  {item.severity && <span className={`severity ${item.severity}`}>{item.severity} severity</span>}
                  {item.previous && <span>follow-up</span>}
                </p>
                <Markdown text={item.body} unsupported={item.unsupported} />
                {item.previous && <Changes item={item} />}
                <Sources item={item} />
              </article>
            ))}
          </section>
        );
      })}
      <p className="quiet">Kept until {fullDate(edition.expiresAt)}, then deleted.</p>
    </main>
  );
}

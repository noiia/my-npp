import type { Item, Source } from './api';
import { plainText } from './diff';

const STATUS: Record<Source['status'], string> = {
  found: 'Quote found on the page',
  not_found: 'Quote not found on the page',
  unreachable: 'Page could not be checked',
  no_quote: 'No quote given',
  pending: 'Still checking',
};

function kind(url: string): string {
  const { hostname, pathname } = new URL(url);
  if (/(^|\.)nvd\.nist\.gov$|(^|\.)cve\.org$/.test(hostname)) return 'CVE record';
  if (hostname === 'github.com' && pathname.includes('/security/advisories')) return 'Security advisory';
  if (hostname === 'github.com' && pathname.includes('/releases')) return 'Release';
  if (/security|advisor/i.test(hostname + pathname)) return 'Security advisory';
  if (/release|changelog/i.test(pathname)) return 'Release notes';
  if (/^docs\.|\/docs\//.test(hostname + pathname)) return 'Documentation';
  if (/blog/i.test(hostname + pathname)) return 'Blog post';
  return 'Article';
}

const words = (s: string) => new Set((s.toLowerCase().match(/[\p{L}\p{N}]+(?:[.-][\p{L}\p{N}]+)*/gu) ?? [])
  .filter((w) => w.length > 3 || /\d/.test(w)));

/** Highlights the words a passage has in common with the other side. */
function Shared({ text, other }: { text: string; other: Set<string> }) {
  return <>{text.split(/([\p{L}\p{N}]+(?:[.-][\p{L}\p{N}]+)*)/u).map((part, i) =>
    i % 2 && other.has(part.toLowerCase()) ? <mark key={i}>{part}</mark> : part)}</>;
}

export function verdict(item: Item): { tone: 'ok' | 'warn' | 'quiet'; text: string } {
  if (item.sources.some((s) => s.status === 'pending')) return { tone: 'quiet', text: 'Checking sources' };
  const missing = item.sources.filter((s) => s.status === 'not_found').length;
  if (missing || item.unsupported?.length) return { tone: 'warn', text: 'Read before trusting' };
  const found = item.sources.filter((s) => s.status === 'found').length;
  if (found) return { tone: 'ok', text: `${found} of ${item.sources.length} quotes confirmed` };
  return { tone: 'quiet', text: 'Could not be checked' };
}

export function Sources({ item }: { item: Item }) {
  const summary = plainText(item.body);
  const summaryWords = words(`${item.title} ${summary}`);
  const { tone, text } = verdict(item);
  return (
    <details className="sources">
      <summary>
        <span>Check the sources ({item.sources.length})</span>
        <span className={`verdict ${tone}`}>{text}</span>
      </summary>
      {item.unsupported?.length ? (
        <p className="warning">Not found on any source page that could be read: <strong>{item.unsupported.join(', ')}</strong></p>
      ) : null}
      {item.sources.map((source) => (
        <article className="source" key={source.url}>
          <p className="source-kind">{kind(source.url)} from {source.site ?? new URL(source.url).hostname}</p>
          <h4><a href={source.url} target="_blank" rel="noreferrer">{source.title}</a></h4>
          {source.description && <p className="source-about">{source.description}</p>}
          {source.quote && (
            <>
              <p className="side">The source says</p>
              <blockquote><Shared text={source.quote} other={summaryWords} /></blockquote>
              <p className="side">Claude wrote</p>
              <p className="claim"><Shared text={summary} other={words(source.quote)} /></p>
            </>
          )}
          <p className={`check ${source.status}`}>{STATUS[source.status]}</p>
        </article>
      ))}
    </details>
  );
}

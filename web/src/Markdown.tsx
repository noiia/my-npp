import { useEffect, useId, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';

function Diagram({ code }: { code: string }) {
  const id = `diagram-${useId().replace(/[^a-z0-9]/gi, '')}`;
  const [svg, setSvg] = useState('');
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let live = true;
    (async () => {
      try {
        const { default: mermaid } = await import('mermaid');
        const dark = matchMedia('(prefers-color-scheme: dark)').matches;
        mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', theme: dark ? 'dark' : 'neutral' });
        const result = await mermaid.render(id, code);
        if (live) setSvg(result.svg);
      } catch {
        if (live) setFailed(true);
      }
    })();
    return () => { live = false; };
  }, [code, id]);

  if (failed) return <pre><code>{code}</code></pre>;
  if (!svg) return <p className="quiet">Drawing the diagram…</p>;
  return <figure className="diagram" dangerouslySetInnerHTML={{ __html: svg }} />;
}

/** Underlines, proofreader style, the facts that no source page contained. */
function markFacts(facts: string[]) {
  const escaped = facts.map((f) => f.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'));
  const pattern = new RegExp(`(v?(?<![\\d.])(?:${escaped.join('|')})(?!\\.?\\d))`, 'i');
  const walk = (node: any) => {
    if (!node.children || node.tagName === 'pre') return;
    node.children = node.children.flatMap((child: any) => {
      if (child.type !== 'text') { walk(child); return [child]; }
      return child.value.split(pattern).map((value: string, i: number) => i % 2
        ? { type: 'element', tagName: 'span', properties: { className: ['unsupported'], title: 'Not found in the sources' },
            children: [{ type: 'text', value }] }
        : { type: 'text', value });
    });
  };
  return () => walk;
}

export function Markdown({ text, unsupported }: { text: string; unsupported?: string[] | null }) {
  return (
    <div className="prose">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        rehypePlugins={unsupported?.length ? [markFacts(unsupported)] : []}
        components={{
          a: ({ href, children }) => <a href={href} target="_blank" rel="noreferrer">{children}</a>,
          img: () => null,
          table: ({ children }) => <div className="scroll"><table>{children}</table></div>,
          pre: ({ node, children }) => {
            const code: any = node?.children[0];
            return code?.properties?.className?.includes('language-mermaid')
              ? <Diagram code={String(code.children[0]?.value ?? '')} />
              : <pre>{children}</pre>;
          },
        }}
      >{text}</ReactMarkdown>
    </div>
  );
}

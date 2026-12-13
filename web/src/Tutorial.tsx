import { useEffect, useRef } from 'react';
import tutorial from '../../TUTORIAL.md?raw';
import type { Me } from './api';
import { Markdown } from './Markdown';

/** TUTORIAL.md from step 2 (the reader already has an account), with their own address filled in. */
export function Tutorial({ endpoint }: { endpoint: string }) {
  const text = tutorial.slice(tutorial.indexOf('## 2.'))
    .replaceAll('<your address>', endpoint)
    .replace(/`https:\/\/[^`]*\/api\/publish\/<your key>`/, `\`${endpoint}\``);
  return <Markdown text={text} />;
}

// shortcut: "seen" is kept per browser, so a new device shows it once more; move to the account if that annoys.
export function TutorialDialog({ me }: { me: Me }) {
  const ref = useRef<HTMLDialogElement>(null);
  const key = `tutorial-seen:${me.username}`;
  useEffect(() => {
    if (!localStorage.getItem(key) && !ref.current?.open) ref.current?.showModal();
  }, [key]);
  return (
    <dialog ref={ref} className="tutorial" aria-labelledby="tutorial-title" onClose={() => localStorage.setItem(key, '1')}>
      <h2 id="tutorial-title">Set up your assistant</h2>
      <p>Your newspaper is written and published by your own assistant (Claude or any other). Here is how to
        connect it. You can find this guide again in Settings.</p>
      <Tutorial endpoint={me.endpoint} />
      <form method="dialog"><button className="primary">Got it</button></form>
    </dialog>
  );
}

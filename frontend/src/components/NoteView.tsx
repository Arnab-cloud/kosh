import { useEffect } from "react";
import Markdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Link, useLocation } from "wouter";
import { removeRecent, touchRecent } from "../lib/recent";
import { timeAgo } from "../lib/time";
import { useNote } from "../notes/useNote";
import { Back } from "./Icons";

export function NoteView({ id }: { id: string }) {
  const { state, retry } = useNote(id);
  const [, navigate] = useLocation();
  const note = state.status === "ready" ? state.note : null;

  useEffect(() => {
    document.title = note ? `${note.title} · Kosh` : "Kosh";
    if (note) touchRecent(note.id, note.title);
  }, [note]);

  // A note that no longer exists should not linger in Recent.
  const gone = state.status === "error" && state.notFound;
  useEffect(() => {
    if (gone) removeRecent(id);
  }, [gone, id]);

  // Cmd/Ctrl+E to edit.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "e" && !e.defaultPrevented) {
        e.preventDefault();
        navigate(`/n/${id}/edit`);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [id, navigate]);

  return (
    <section className="note">
      <header className="note-bar">
        <Link href="/" className="back"><Back /> Home</Link>
        <span className="muted bar-meta">{note && `Edited ${timeAgo(note.updatedAt)}`}</span>
        {note && <Link href={`/n/${id}/edit`} className="btn small" title="Edit (Ctrl E)">Edit</Link>}
      </header>

      <div className="scroll">
        <div className="column">
          {state.status === "loading" && <p className="muted">Loading…</p>}
          {state.status === "error" && (
            <div className="empty">
              <p>{state.notFound ? "This note doesn't exist." : state.message}</p>
              {state.notFound ? <Link href="/" className="link">Back home</Link> : <button className="btn" onClick={retry}>Try again</button>}
            </div>
          )}
          {note && (
            <article>
              <h1 className="title">{note.title}</h1>
              {note.body.trim() ? (
                <div className="prose">
                  <Markdown
                    remarkPlugins={[remarkGfm]}
                    components={{ a: (p) => <a href={p.href} target="_blank" rel="noopener noreferrer">{p.children}</a> }}
                  >
                    {note.body}
                  </Markdown>
                </div>
              ) : (
                <p className="muted">
                  Empty note. <Link href={`/n/${id}/edit`} className="link">Start writing</Link>
                </p>
              )}
            </article>
          )}
        </div>
      </div>
    </section>
  );
}

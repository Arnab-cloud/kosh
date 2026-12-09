import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "wouter";
import { updateNote, type Note } from "../api/client";
import { createAutosaver, type SaveStatus } from "../lib/autosave";
import { createEditor } from "../editor/editor";
import { useNotes } from "../notes/NotesContext";
import { useNote } from "../notes/useNote";
import { Back } from "./Icons";

export function NoteEditor({ id }: { id: string }) {
  const { state, retry } = useNote(id);

  if (state.status === "ready") return <Editor key={id} note={state.note} />;
  return (
    <section className="note">
      <header className="note-bar">
        <Link href="/" className="back" aria-label="Back to notes"><Back /></Link>
      </header>
      <div className="scroll">
        <div className="column">
          {state.status === "loading" ? (
            <p className="muted">Loading…</p>
          ) : (
            <div className="empty">
              <p>{state.message}</p>
              <button className="btn" onClick={retry}>Try again</button>
            </div>
          )}
        </div>
      </div>
    </section>
  );
}

const STATUS_TEXT: Record<SaveStatus, string> = {
  saved: "Saved",
  dirty: "Unsaved changes",
  saving: "Saving…",
  error: "Couldn't save",
};

function Editor({ note }: { note: Note }) {
  const { refresh } = useNotes();
  const [, navigate] = useLocation();
  const [title, setTitle] = useState(note.title);
  const [status, setStatus] = useState<SaveStatus>("saved");
  const [problem, setProblem] = useState("");
  const host = useRef<HTMLDivElement>(null);
  const titleInput = useRef<HTMLInputElement>(null);
  const editor = useRef<ReturnType<typeof createEditor> | null>(null);
  const value = useRef({ title: note.title, body: note.body });

  const [saver] = useState(() =>
    createAutosaver<{ title: string; body: string }>({
      onStatus: (s, err) => {
        setStatus(s);
        setProblem(s === "error" ? (err as Error).message : "");
      },
      save: async (v) => {
        if (!v.title.trim()) throw new Error("Add a title to save");
        await updateNote(note.id, { title: v.title.trim(), body: v.body });
        refresh(); // stable identity, safe to capture once
      },
    }),
  );

  const change = (patch: Partial<{ title: string; body: string }>) => {
    value.current = { ...value.current, ...patch };
    saver.update(value.current);
  };

  // Mount the CodeMirror editor.
  useEffect(() => {
    const ed = createEditor({
      parent: host.current!,
      doc: note.body,
      onChange: (body) => change({ body }),
      onSave: () => void saver.flush(),
    });
    editor.current = ed;
    // Fresh notes start as "Untitled": select it so typing replaces it.
    if (note.title === "Untitled" && !note.body) titleInput.current?.select();
    else ed.focusEnd();
    return () => {
      ed.destroy();
      editor.current = null;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Flush when leaving: tab hidden, tab closed, or navigating away.
  useEffect(() => {
    const onHide = () => document.visibilityState === "hidden" && void saver.flush();
    const onUnload = (e: BeforeUnloadEvent) => {
      if (saver.isDirty()) {
        void saver.flush();
        e.preventDefault();
      }
    };
    document.addEventListener("visibilitychange", onHide);
    window.addEventListener("beforeunload", onUnload);
    return () => {
      document.removeEventListener("visibilitychange", onHide);
      window.removeEventListener("beforeunload", onUnload);
      saver.dispose();
      void saver.flush();
    };
  }, [saver]);

  async function done() {
    await saver.flush();
    if (!saver.isDirty()) navigate(`/n/${note.id}`);
  }

  // Cmd/Ctrl+S saves, Cmd/Ctrl+E finishes (the editor handles its own Mod-s).
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.defaultPrevented) return;
      const k = e.key.toLowerCase();
      if (k === "s") {
        e.preventDefault();
        void saver.flush();
      } else if (k === "e") {
        e.preventDefault();
        void done();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    document.title = `${title || "Untitled"} · Kosh`;
  }, [title]);

  return (
    <section className="note">
      <header className="note-bar">
        <Link href={`/n/${note.id}`} className="back" aria-label="Back to note"><Back /></Link>
        <span className={"bar-meta status " + status} role="status" title={problem}>
          {STATUS_TEXT[status]}
          {problem && <> · {problem}</>}
        </span>
        <button className="btn primary small" onClick={done} title="Done (Ctrl E)">Done</button>
      </header>

      <div className="scroll">
        <div className="column">
          <input
            ref={titleInput}
            className="title title-input"
            aria-label="Title"
            placeholder="Title"
            maxLength={255}
            value={title}
            onChange={(e) => {
              setTitle(e.target.value);
              change({ title: e.target.value });
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                editor.current?.focus();
              }
            }}
          />
          <div
            className="editor-host"
            ref={host}
            onClick={(e) => e.target === host.current && editor.current?.focusEnd()}
          />
        </div>
      </div>
    </section>
  );
}

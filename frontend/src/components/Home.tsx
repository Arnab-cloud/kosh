import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { Link, useLocation } from "wouter";
import { createNote } from "../api/client";
import { getRecent } from "../lib/recent";
import { useTheme } from "../lib/theme";
import { timeAgo } from "../lib/time";
import { useNoteSearch } from "../notes/useNoteSearch";
import { Moon, Plus, Sun } from "./Icons";

interface Row {
  id: string;
  title: string;
  excerpt?: string;
  time: string;
}

export function Home({ onSignOut }: { onSignOut: () => void }) {
  const [, navigate] = useLocation();
  const { theme, toggle } = useTheme();
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(0);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState("");
  const input = useRef<HTMLInputElement>(null);

  const recent = useMemo(() => getRecent(), []);
  const typed = q.trim();
  const search = useNoteSearch(q, recent.length > 0);

  useEffect(() => {
    document.title = "Kosh";
    input.current?.focus();
  }, []);

  // Cmd/Ctrl+K: focus the search box.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        input.current?.focus();
        input.current?.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // What to show: search results, recents, or (on a fresh browser) the latest notes.
  const settled = search.resultsFor === typed;
  let heading = "Recent";
  let rows: Row[];
  if (typed) {
    heading = "Results";
    rows = settled ? search.items.map((n) => ({ id: n.id, title: n.title, excerpt: n.excerpt, time: timeAgo(n.updatedAt) })) : [];
  } else if (recent.length) {
    rows = recent.map((r) => ({ id: r.id, title: r.title, time: `opened ${timeAgo(r.openedAt)}` }));
  } else {
    heading = "Latest";
    rows = settled ? search.items.map((n) => ({ id: n.id, title: n.title, excerpt: n.excerpt, time: timeAgo(n.updatedAt) })) : [];
  }
  const active = typed ? Math.min(sel, rows.length - 1) : -1;

  async function newNote(title = "Untitled") {
    setCreating(true);
    setCreateError("");
    try {
      const { id } = await createNote({ title, body: "" });
      navigate(`/n/${id}/edit`);
    } catch (e) {
      setCreateError((e as Error).message);
      setCreating(false);
    }
  }

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape" && q) {
      setQ("");
      setSel(0);
      return;
    }
    if (!typed || rows.length === 0) return;
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setSel(Math.min(active + 1, rows.length - 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setSel(Math.max(active - 1, 0));
    } else if (e.key === "Enter") {
      e.preventDefault();
      navigate(`/n/${rows[active].id}`);
    }
  }

  const loading = (typed || recent.length === 0) && !settled && search.status !== "error";
  const noMatches = typed && settled && rows.length === 0;

  return (
    <div className="page">
      <header className="home-bar">
        <span className="brand">Kosh</span>
        <span className="spacer" />
        <button className="link muted-link" onClick={onSignOut}>Sign out</button>
        <button className="icon-btn" onClick={toggle} aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"} title="Toggle theme">
          {theme === "dark" ? <Sun /> : <Moon />}
        </button>
      </header>

      <main className="home">
        <div className="home-search">
          <input
            ref={input}
            className="search"
            type="search"
            placeholder="Search notes…"
            aria-label="Search notes"
            autoComplete="off"
            value={q}
            onChange={(e) => {
              setQ(e.target.value);
              setSel(0);
            }}
            onKeyDown={onKeyDown}
          />
          <button className="btn primary" onClick={() => newNote()} disabled={creating}>
            <Plus /> {creating ? "Creating…" : "New note"}
          </button>
        </div>
        {createError && <p className="error" role="alert">{createError}</p>}

        {(rows.length > 0 || loading) && <h2 className="section">{heading}</h2>}
        {loading && <p className="muted">{typed ? "Searching…" : "Loading…"}</p>}
        {search.status === "error" && (typed || recent.length === 0) && (
          <p className="error">
            {search.error} <button className="link" onClick={search.retry}>Retry</button>
          </p>
        )}

        <nav aria-label={heading}>
          {rows.map((r, i) => (
            <Link key={r.id} href={`/n/${r.id}`} className={"item" + (i === active ? " active" : "")}>
              <span className="item-title">{r.title}</span>
              {r.excerpt && <span className="item-excerpt">{r.excerpt}</span>}
              <span className="item-time">{r.time}</span>
            </Link>
          ))}
        </nav>

        {typed && settled && search.hasMore && (
          <button className="link" onClick={search.loadMore}>Show more</button>
        )}
        {noMatches && (
          <p className="muted">
            No notes match “{typed}”.{" "}
            <button className="link" onClick={() => newNote(typed.slice(0, 255))} disabled={creating}>
              Create a note with this title
            </button>
          </p>
        )}
        {!typed && settled && rows.length === 0 && recent.length === 0 && (
          <p className="muted">No notes yet. Create your first one.</p>
        )}
      </main>
    </div>
  );
}

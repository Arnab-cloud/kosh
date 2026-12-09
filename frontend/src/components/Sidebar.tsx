import { useEffect, useRef, useState } from "react";
import { Link, useLocation } from "wouter";
import { createNote } from "../api/client";
import { timeAgo } from "../lib/time";
import { useActiveNoteId } from "../lib/route";
import { useTheme } from "../lib/theme";
import { useNotes } from "../notes/NotesContext";
import { Moon, Plus, Sun } from "./Icons";

export function Sidebar({ onSignOut }: { onSignOut: () => void }) {
  const { q, setQ, items, total, status, error, hasMore, loadMore, refresh } = useNotes();
  const { theme, toggle } = useTheme();
  const [, navigate] = useLocation();
  const activeId = useActiveNoteId();
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState("");
  const search = useRef<HTMLInputElement>(null);

  // Cmd/Ctrl+K jumps to search.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        search.current?.focus();
        search.current?.select();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  async function newNote() {
    setCreating(true);
    setCreateError("");
    try {
      const { id } = await createNote({ title: "Untitled", body: "" });
      refresh();
      navigate(`/n/${id}/edit`);
    } catch (e) {
      setCreateError((e as Error).message);
    } finally {
      setCreating(false);
    }
  }

  const searching = q.trim() !== "";

  return (
    <aside className="sidebar">
      <div className="sidebar-top">
        <Link href="/" className="brand">Kosh</Link>
        <button className="btn primary small" onClick={newNote} disabled={creating}>
          <Plus /> {creating ? "Creating…" : "New note"}
        </button>
      </div>
      <input
        ref={search}
        className="search"
        type="search"
        placeholder="Search notes  (Ctrl K)"
        aria-label="Search notes"
        value={q}
        onChange={(e) => setQ(e.target.value)}
      />
      {createError && <p className="error pad" role="alert">{createError}</p>}

      <nav className="list" aria-label="Notes">
        {status === "loading" && items.length === 0 && <p className="muted pad">Loading…</p>}
        {status === "error" && (
          <p className="error pad">
            {error} <button className="link" onClick={refresh}>Retry</button>
          </p>
        )}
        {status === "ready" && items.length === 0 && (
          <p className="muted pad">{searching ? `No notes match “${q.trim()}”.` : "No notes yet."}</p>
        )}
        {items.map((n) => (
          <Link key={n.id} href={`/n/${n.id}`} className={"item" + (activeId === n.id ? " active" : "")}>
            <span className="item-title">{n.title}</span>
            {n.excerpt && <span className="item-excerpt">{n.excerpt}</span>}
            <span className="item-time">{timeAgo(n.updatedAt)}</span>
          </Link>
        ))}
        {hasMore && (
          <button className="link pad" onClick={loadMore}>Show more ({total - items.length} left)</button>
        )}
      </nav>

      <div className="sidebar-bottom">
        <button className="link" onClick={onSignOut}>Sign out</button>
        <button className="icon-btn" onClick={toggle} aria-label={theme === "dark" ? "Switch to light mode" : "Switch to dark mode"} title="Toggle theme">
          {theme === "dark" ? <Sun /> : <Moon />}
        </button>
      </div>
    </aside>
  );
}

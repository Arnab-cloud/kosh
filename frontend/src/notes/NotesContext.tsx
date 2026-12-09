import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { listNotes, type NoteSummary } from "../api/client";

interface NotesState {
  q: string;
  setQ: (q: string) => void;
  items: NoteSummary[];
  total: number;
  status: "loading" | "ready" | "error";
  error: string;
  hasMore: boolean;
  loadMore: () => void;
  /** Re-fetch from page 1 (after a create or save). */
  refresh: () => void;
}

const Ctx = createContext<NotesState | null>(null);
export const useNotes = () => {
  const v = useContext(Ctx);
  if (!v) throw new Error("useNotes outside NotesProvider");
  return v;
};

export function NotesProvider({ children }: { children: ReactNode }) {
  const [q, setQ] = useState("");
  const [items, setItems] = useState<NoteSummary[]>([]);
  const [page, setPage] = useState(1);
  const [totalPages, setTotalPages] = useState(0);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState<NotesState["status"]>("loading");
  const [error, setError] = useState("");
  const [version, setVersion] = useState(0);
  const seq = useRef(0); // ignore responses from superseded requests

  // Debounce typing in the search box; the first load is immediate.
  const [query, setQuery] = useState("");
  useEffect(() => {
    const id = setTimeout(() => {
      setQuery(q.trim());
      setPage(1); // a new search starts again from page 1
    }, 250);
    return () => clearTimeout(id);
  }, [q]);

  useEffect(() => {
    const mine = ++seq.current;
    listNotes({ q: query, page })
      .then((r) => {
        if (mine !== seq.current) return;
        setItems((prev) => (page === 1 ? r.data : [...prev, ...r.data]));
        setTotalPages(r.totalPages);
        setTotal(r.totalItems);
        setStatus("ready");
      })
      .catch((e: Error) => {
        if (mine !== seq.current) return;
        setError(e.message);
        setStatus("error");
      });
  }, [query, page, version]);

  const refresh = useCallback(() => {
    setPage(1);
    setVersion((v) => v + 1);
  }, []);

  return (
    <Ctx.Provider
      value={{
        q,
        setQ,
        items,
        total,
        status,
        error,
        hasMore: page < totalPages,
        loadMore: () => setPage((p) => p + 1),
        refresh,
      }}
    >
      {children}
    </Ctx.Provider>
  );
}

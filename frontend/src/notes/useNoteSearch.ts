import { useEffect, useRef, useState } from "react";
import { listNotes, type NoteSummary } from "../api/client";

/**
 * Debounced search against the API. With an empty query it returns the latest
 * notes, unless `skipEmpty` is set (the page already has something to show).
 */
export function useNoteSearch(raw: string, skipEmpty: boolean) {
  const [query, setQuery] = useState("");
  const [page, setPage] = useState(1);
  const [items, setItems] = useState<NoteSummary[]>([]);
  const [totalPages, setTotalPages] = useState(0);
  const [resultsFor, setResultsFor] = useState<string | null>(null);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);
  const seq = useRef(0); // ignore responses from superseded requests

  useEffect(() => {
    const id = setTimeout(() => {
      setQuery(raw.trim());
      setPage(1); // a new search starts again from page 1
    }, 250);
    return () => clearTimeout(id);
  }, [raw]);

  const idle = query === "" && skipEmpty;
  useEffect(() => {
    if (idle) return;
    const mine = ++seq.current;
    listNotes({ q: query, page, limit: query ? 20 : 10 })
      .then((r) => {
        if (mine !== seq.current) return;
        setItems((prev) => (page === 1 ? r.data : [...prev, ...r.data]));
        setTotalPages(r.totalPages);
        setResultsFor(query);
        setStatus("ready");
      })
      .catch((e: Error) => {
        if (mine !== seq.current) return;
        setError(e.message);
        setStatus("error");
      });
  }, [query, page, idle, attempt]);

  return {
    /** The query the current `items` answer, or null before the first response. */
    resultsFor,
    items,
    status,
    error,
    hasMore: page < totalPages,
    loadMore: () => setPage((p) => p + 1),
    retry: () => {
      setStatus("loading");
      setPage(1);
      setAttempt((a) => a + 1);
    },
  };
}

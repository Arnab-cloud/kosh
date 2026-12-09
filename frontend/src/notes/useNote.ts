import { useCallback, useEffect, useState } from "react";
import { getNote, type Note } from "../api/client";

type State =
  | { status: "loading" }
  | { status: "error"; message: string; notFound: boolean }
  | { status: "ready"; note: Note };

export function useNote(id: string) {
  const [state, setState] = useState<State>({ status: "loading" });
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let cancelled = false;
    getNote(id)
      .then((note) => !cancelled && setState({ status: "ready", note }))
      .catch((e: Error & { status?: number }) => {
        if (!cancelled) setState({ status: "error", message: e.message, notFound: e.status === 404 || e.status === 400 });
      });
    return () => {
      cancelled = true;
    };
  }, [id, attempt]);

  // Callers are keyed by note id, so a new id always starts as "loading".
  const retry = useCallback(() => {
    setState({ status: "loading" });
    setAttempt((a) => a + 1);
  }, []);
  return { state, retry };
}

import { useLocation } from "wouter";

/** The id of the note in the URL (/n/:id or /n/:id/edit), or null. */
export function useActiveNoteId(): string | null {
  const [loc] = useLocation();
  return /^\/n\/([^/]+)/.exec(loc)?.[1] ?? null;
}

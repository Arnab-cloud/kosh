import type { components } from "./schema";

export type Note = components["schemas"]["Note"];
export type NoteInput = components["schemas"]["NoteInput"];
export type NoteSummary = components["schemas"]["NoteSummary"];
export type NoteList = components["schemas"]["NoteList"];
type Problem = components["schemas"]["Problem"];

const BASE = (import.meta.env.VITE_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const TOKEN_KEY = "kosh.token";

// The free-tier backend sleeps when idle; a cold start can take ~a minute.
const TIMEOUT_MS = 70_000;
const SLOW_AFTER_MS = 2_500;

export class ApiError extends Error {
  constructor(
    public status: number, // 0 = could not reach the server
    message: string,
    public fieldErrors: { field: string; message: string }[] = [],
  ) {
    super(message);
  }
}

// ---- token ----------------------------------------------------------------

export const token = {
  get: () => localStorage.getItem(TOKEN_KEY),
  set: (v: string) => localStorage.setItem(TOKEN_KEY, v),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

// ---- "waking the server" signal ---------------------------------------------

type Listener = () => void;
const listeners = new Set<Listener>();
let slowCount = 0;
const bump = (d: number) => {
  slowCount += d;
  listeners.forEach((l) => l());
};
export const slowRequests = {
  subscribe(l: Listener) {
    listeners.add(l);
    return () => listeners.delete(l);
  },
  isSlow: () => slowCount > 0,
};

let onUnauthorized: Listener = () => {};
export const setUnauthorizedHandler = (fn: Listener) => (onUnauthorized = fn);

// ---- request --------------------------------------------------------------

async function request<T>(path: string, init: RequestInit = {}, authToken = token.get()): Promise<T> {
  const ctrl = new AbortController();
  const timeout = setTimeout(() => ctrl.abort(), TIMEOUT_MS);
  let slow = false;
  const slowTimer = setTimeout(() => {
    slow = true;
    bump(1);
  }, SLOW_AFTER_MS);

  try {
    const res = await fetch(BASE + path, {
      ...init,
      signal: ctrl.signal,
      headers: {
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...(authToken ? { Authorization: `Bearer ${authToken}` } : {}),
      },
    });

    if (!res.ok) {
      let p: Partial<Problem> = {};
      try {
        p = await res.json();
      } catch {
        /* non-JSON error body */
      }
      if (res.status === 401) onUnauthorized();
      throw new ApiError(res.status, p.detail || p.title || res.statusText, p.errors);
    }
    return (res.status === 204 ? undefined : await res.json()) as T;
  } catch (e) {
    if (e instanceof ApiError) throw e;
    throw new ApiError(0, ctrl.signal.aborted ? "The server took too long to respond." : "Can't reach the server.");
  } finally {
    clearTimeout(timeout);
    clearTimeout(slowTimer);
    if (slow) bump(-1);
  }
}

// ---- endpoints --------------------------------------------------------------

export function listNotes(params: { q?: string; page?: number; limit?: number }) {
  const qs = new URLSearchParams();
  if (params.q) qs.set("q", params.q);
  if (params.page) qs.set("page", String(params.page));
  qs.set("limit", String(params.limit ?? 30));
  return request<NoteList>(`/v1/notes?${qs}`);
}

export const getNote = (id: string) => request<Note>(`/v1/notes/${id}`);

export const createNote = (input: NoteInput) =>
  request<components["schemas"]["CreatedNote"]>("/v1/notes", { method: "POST", body: JSON.stringify(input) });

export const updateNote = (id: string, input: NoteInput) =>
  request<void>(`/v1/notes/${id}`, { method: "PUT", body: JSON.stringify(input) });

/** Validates a token without storing it. Rejects with ApiError(401) if wrong. */
export const checkToken = (t: string) =>
  request<NoteList>("/v1/notes?limit=1", {}, t).then(() => undefined);

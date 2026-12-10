/**
 * Recently opened notes. Metadata only (id, title, when), kept in this browser's
 * localStorage. The note content always comes from the API.
 */
export interface RecentNote {
  id: string;
  title: string;
  openedAt: string; // ISO
}

const KEY = "kosh.recent";
const MAX = 12;

type Store = Pick<Storage, "getItem" | "setItem">;
const defaultStore = (): Store | null => {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null; // storage blocked
  }
};

export function getRecent(store: Store | null = defaultStore()): RecentNote[] {
  try {
    const list = JSON.parse(store?.getItem(KEY) ?? "[]");
    return Array.isArray(list)
      ? list.filter((r): r is RecentNote => typeof r?.id === "string" && typeof r?.title === "string" && typeof r?.openedAt === "string")
      : [];
  } catch {
    return [];
  }
}

function write(list: RecentNote[], store: Store | null) {
  try {
    store?.setItem(KEY, JSON.stringify(list.slice(0, MAX)));
  } catch {
    /* quota or blocked: recents are a convenience, ignore */
  }
}

/** Mark a note as just opened (or retitle it) and move it to the top. */
export function touchRecent(id: string, title: string, store: Store | null = defaultStore(), now = new Date()) {
  const rest = getRecent(store).filter((r) => r.id !== id);
  write([{ id, title, openedAt: now.toISOString() }, ...rest], store);
}

export function removeRecent(id: string, store: Store | null = defaultStore()) {
  write(getRecent(store).filter((r) => r.id !== id), store);
}

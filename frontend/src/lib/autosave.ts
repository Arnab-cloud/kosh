export type SaveStatus = "saved" | "dirty" | "saving" | "error";

interface Options<T> {
  save: (value: T) => Promise<void>;
  onStatus: (s: SaveStatus, error?: unknown) => void;
  /** Delay between the first unsaved change and the save. */
  delayMs?: number;
}

/**
 * Autosave rules (frontend/README.md): wait 15 s, only when dirty, never two
 * saves in flight. Edits made while a save is running are picked up by the next
 * save. A failed save stays dirty and is retried on the next tick.
 */
export function createAutosaver<T>({ save, onStatus, delayMs = 15_000 }: Options<T>) {
  let latest: T;
  let dirty = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let inflight: Promise<void> | null = null;

  const schedule = () => {
    if (timer === undefined) timer = setTimeout(() => void flush(), delayMs);
  };

  async function run() {
    clearTimeout(timer);
    timer = undefined;
    if (!dirty) return;
    const snapshot = latest;
    dirty = false;
    onStatus("saving");
    try {
      await save(snapshot);
      onStatus(dirty ? "dirty" : "saved");
    } catch (e) {
      dirty = true;
      onStatus("error", e);
      schedule();
    }
    if (dirty) schedule();
  }

  /** Save now if dirty. Waits for any in-flight save first. Never overlaps. */
  async function flush() {
    while (inflight) await inflight;
    if (!dirty) return;
    inflight = run().finally(() => (inflight = null));
    await inflight;
  }

  return {
    /** Record the latest value. Call on every change. */
    update(value: T) {
      latest = value;
      dirty = true;
      onStatus("dirty");
      schedule();
    },
    flush,
    isDirty: () => dirty,
    dispose() {
      clearTimeout(timer);
      timer = undefined;
    },
  };
}

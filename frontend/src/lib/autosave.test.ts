import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createAutosaver } from "./autosave";

const tick = () => vi.advanceTimersByTimeAsync(0);

describe("createAutosaver", () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it("does nothing until something changes", async () => {
    const save = vi.fn().mockResolvedValue(undefined);
    createAutosaver({ save, onStatus: () => {} });
    await vi.advanceTimersByTimeAsync(60_000);
    expect(save).not.toHaveBeenCalled();
  });

  it("saves the latest value 15 s after the first change", async () => {
    const save = vi.fn().mockResolvedValue(undefined);
    const a = createAutosaver<string>({ save, onStatus: () => {} });
    a.update("a");
    await vi.advanceTimersByTimeAsync(10_000);
    a.update("ab");
    await vi.advanceTimersByTimeAsync(5_000);
    expect(save).toHaveBeenCalledTimes(1);
    expect(save).toHaveBeenCalledWith("ab");
  });

  it("never runs two saves at once and saves edits made mid-flight afterwards", async () => {
    let release!: () => void;
    let active = 0;
    let maxActive = 0;
    const save = vi.fn(async () => {
      active++;
      maxActive = Math.max(maxActive, active);
      await new Promise<void>((r) => (release = r));
      active--;
    });
    const a = createAutosaver<string>({ save, onStatus: () => {} });
    a.update("one");
    const first = a.flush();
    await tick();
    a.update("two");
    const second = a.flush(); // must wait for the first
    await tick();
    expect(save).toHaveBeenCalledTimes(1);
    release();
    await first;
    await tick();
    release();
    await second;
    expect(save).toHaveBeenCalledTimes(2);
    expect(save).toHaveBeenLastCalledWith("two");
    expect(maxActive).toBe(1);
  });

  it("keeps the note dirty after a failure and retries", async () => {
    const save = vi.fn().mockRejectedValueOnce(new Error("boom")).mockResolvedValue(undefined);
    const statuses: string[] = [];
    const a = createAutosaver<string>({ save, onStatus: (s) => statuses.push(s) });
    a.update("x");
    await vi.advanceTimersByTimeAsync(15_000);
    expect(a.isDirty()).toBe(true);
    await vi.advanceTimersByTimeAsync(15_000);
    expect(save).toHaveBeenCalledTimes(2);
    expect(statuses.at(-1)).toBe("saved");
    expect(a.isDirty()).toBe(false);
  });
});

import { describe, expect, it } from "vitest";
import { getRecent, removeRecent, touchRecent } from "./recent";

const memory = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe("recent notes", () => {
  it("puts the latest opened note first, without duplicates", () => {
    const s = memory();
    touchRecent("a", "A", s);
    touchRecent("b", "B", s);
    touchRecent("a", "A renamed", s);
    expect(getRecent(s).map((r) => [r.id, r.title])).toEqual([["a", "A renamed"], ["b", "B"]]);
  });

  it("keeps at most 12", () => {
    const s = memory();
    for (let i = 0; i < 20; i++) touchRecent(String(i), `n${i}`, s);
    const list = getRecent(s);
    expect(list).toHaveLength(12);
    expect(list[0].id).toBe("19");
  });

  it("removes a note", () => {
    const s = memory();
    touchRecent("a", "A", s);
    touchRecent("b", "B", s);
    removeRecent("a", s);
    expect(getRecent(s).map((r) => r.id)).toEqual(["b"]);
  });

  it("survives corrupt or missing storage", () => {
    const s = memory();
    s.setItem("kosh.recent", "{not json");
    expect(getRecent(s)).toEqual([]);
    expect(getRecent(null)).toEqual([]);
    expect(() => touchRecent("a", "A", null)).not.toThrow();
  });
});

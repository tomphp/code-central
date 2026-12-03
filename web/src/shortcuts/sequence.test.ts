// The Keyboard shortcuts' sequence reader, read key by key against the table.
import { describe, expect, it } from "vitest";
import { readKey, SEQUENCE_TIMEOUT_MS } from "./sequence";

describe("readKey", () => {
  it.each([
    ["g i", "go-inbox"],
    ["g r", "go-requirements"],
    ["g t", "go-tickets"],
    ["g b", "go-board"],
    ["g a", "go-activity"],
    ["g f", "go-focus"],
  ])("%s is %s", (keys, action) => {
    const [first, second] = keys.split(" ");
    const started = readKey(undefined, first, 1000);
    expect(started).toEqual({ pending: { key: first, at: 1000 } });
    expect(readKey(started.pending, second, 1100)).toEqual({ action });
  });

  it("acts on a second key at the end of the window", () => {
    expect(readKey({ key: "g", at: 0 }, "b", SEQUENCE_TIMEOUT_MS)).toEqual({ action: "go-board" });
  });

  it("drops a first key once the window has passed, reading the key on its own", () => {
    expect(readKey({ key: "g", at: 0 }, "b", SEQUENCE_TIMEOUT_MS + 1)).toEqual({});
    expect(readKey({ key: "g", at: 0 }, "g", SEQUENCE_TIMEOUT_MS + 1)).toEqual({ pending: { key: "g", at: SEQUENCE_TIMEOUT_MS + 1 } });
  });

  it("cancels on an unknown second key without reading it as a first key", () => {
    expect(readKey({ key: "g", at: 0 }, "x", 100)).toEqual({});
    expect(readKey({ key: "g", at: 0 }, "g", 100)).toEqual({});
  });

  it("cancels on Escape", () => {
    expect(readKey({ key: "g", at: 0 }, "Escape", 100)).toEqual({});
  });

  it("does nothing on a key that starts no shortcut", () => {
    expect(readKey(undefined, "i", 0)).toEqual({});
    expect(readKey(undefined, "Escape", 0)).toEqual({});
  });
});

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { rememberedListPatch, storedList, storeList } from "./rememberedList";

describe("the Remembered list", () => {
  beforeEach(() => localStorage.clear());
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    ["Needs Me", {}],
    ["All Tickets", { list: "tickets" }],
    ["Specs", { list: "requirements" }],
    ["a State", { state: "Ready" }],
  ] as const)("keeps %s", (_, pick) => {
    storeList(pick);
    expect(storedList()).toEqual(pick);
  });

  it("is Needs Me with none kept, an unknown token or an unknown State", () => {
    expect(storedList()).toEqual({});
    localStorage.setItem("code-central.inbox.list", "nonsense");
    expect(storedList()).toEqual({});
    localStorage.setItem("code-central.inbox.list", "Retired");
    expect(storedList()).toEqual({});
  });

  it("is Needs Me, without errors, where localStorage throws", () => {
    const denied = () => {
      throw new Error("denied");
    };
    vi.stubGlobal("localStorage", { getItem: denied, setItem: denied });
    expect(() => storeList({ list: "tickets" })).not.toThrow();
    expect(storedList()).toEqual({});
  });

  it("opens the Inbox on it, keeping the Project and grouping and clearing the selection", () => {
    storeList({ state: "Ready" });
    expect(
      rememberedListPatch({ view: "board", project: "beta", group: "spec", ticket: "beta-1", requirement: "beta-2", open: "beta-3" }),
    ).toEqual({
      view: "inbox",
      project: "beta",
      group: "spec",
      state: "Ready",
      list: undefined,
      requirement: undefined,
      ticket: undefined,
      open: undefined,
    });
  });
});

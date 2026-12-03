import { afterEach, describe, expect, it, vi } from "vitest";
import { clearUnsent, storedLastProject, storedUnsent, storeLastProject, storeUnsent } from "./newPreference";

describe("the New popups' preferences where localStorage throws", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("keeps the Last Project and each kind's Unsent text in memory", () => {
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("denied");
      },
      setItem: () => {
        throw new Error("denied");
      },
      removeItem: () => {
        throw new Error("denied");
      },
    });
    storeLastProject("beta");
    storeUnsent("bug", "A bug");
    expect(storedLastProject()).toBe("beta");
    expect(storedUnsent("bug")).toBe("A bug");
    expect(storedUnsent("map")).toBe("");
    clearUnsent("bug");
    expect(storedUnsent("bug")).toBe("");
  });
});

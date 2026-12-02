import { expect, it } from "vitest";
import { exactIdOf } from "./query";

it("reads a number or #number as an ID in the current Project, and none without one", () => {
  expect(exactIdOf(" 12 ", "acme", ["acme"])).toBe("acme-12");
  expect(exactIdOf("#12", "acme", ["acme"])).toBe("acme-12");
  expect(exactIdOf("12", undefined, ["acme", "zeta"])).toBeUndefined();
});

it("reads a full ID, in any case, only in a Project searched", () => {
  expect(exactIdOf("ZETA-3", undefined, ["acme", "zeta"])).toBe("zeta-3");
  expect(exactIdOf("utf-8", undefined, ["acme", "zeta"])).toBeUndefined();
  expect(exactIdOf("login page", "acme", ["acme"])).toBeUndefined();
});

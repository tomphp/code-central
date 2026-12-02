import { describe, expect, it } from "vitest";
import { joinHarnessArgs, splitHarnessArgs } from "./harnessArgs";

describe("joinHarnessArgs", () => {
  it("joins with spaces", () => {
    expect(joinHarnessArgs(["--max-turns", "5"])).toBe("--max-turns 5");
  });

  it("quotes an argument that holds a space or tab, as the Factory prints it", () => {
    expect(joinHarnessArgs(["--append-system-prompt", "be brief", "a\tb"])).toBe('--append-system-prompt "be brief" "a\tb"');
  });

  it("quotes what would otherwise read back differently", () => {
    expect(joinHarnessArgs(["", 'say "hi"', "a\\b", 'x"y'])).toBe('"" "say \\"hi\\"" "a\\\\b" "x\\"y"');
  });

  it("is empty for none", () => {
    expect(joinHarnessArgs([])).toBe("");
  });
});

describe("splitHarnessArgs", () => {
  it("splits on whitespace", () => {
    expect(splitHarnessArgs("  --max-turns   5\n--verbose ")).toEqual(["--max-turns", "5", "--verbose"]);
  });

  it("keeps a double-quoted argument whole, with its escapes", () => {
    expect(splitHarnessArgs('--p "be brief" "say \\"hi\\"" "a\\\\b"')).toEqual(["--p", "be brief", 'say "hi"', "a\\b"]);
  });

  it("keeps a single-quoted argument whole and literal", () => {
    expect(splitHarnessArgs("--p 'be \"very\" brief'")).toEqual(["--p", 'be "very" brief']);
  });

  it("joins quoted and bare parts of one argument", () => {
    expect(splitHarnessArgs('--p="be brief"')).toEqual(["--p=be brief"]);
  });

  it("keeps an empty quoted argument", () => {
    expect(splitHarnessArgs('a "" b')).toEqual(["a", "", "b"]);
  });

  it("is empty for blank text", () => {
    expect(splitHarnessArgs("  \n")).toEqual([]);
  });

  it("round-trips whatever joinHarnessArgs makes", () => {
    const args = ["--p", "be brief", "", 'say "hi"', "a\\b", "it's", "x\ty"];
    expect(splitHarnessArgs(joinHarnessArgs(args))).toEqual(args);
  });

  it("names an unclosed quote", () => {
    expect(() => splitHarnessArgs('--p "be brief')).toThrow("unclosed double quote");
    expect(() => splitHarnessArgs("--p 'be brief")).toThrow("unclosed single quote");
  });
});

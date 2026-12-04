import { describe, expect, it } from "vitest";
import { qrModules } from "./qr";

const draw = (modules: boolean[][]) => modules.map((row) => row.map((dark) => (dark ? "#" : ".")).join(""));

describe("qrModules", () => {
  // Decoded back to its text with OpenCV's QR detector when it was pinned.
  it("encodes a short URL as a version 2 code", () => {
    expect(draw(qrModules("https://a.ts.net"))).toEqual([
      "#######.#.#..###..#######",
      "#.....#.##...###..#.....#",
      "#.###.#.####.##...#.###.#",
      "#.###.#..##...###.#.###.#",
      "#.###.#.##...#.#..#.###.#",
      "#.....#...#####.#.#.....#",
      "#######.#.#.#.#.#.#######",
      "..........#...#.#........",
      "#..######.#..###.#..#.###",
      "##.##....####.##....####.",
      "##.#..#...#...###..###..#",
      "##..##.###....#..#...####",
      "..#.#.##.###.####.##....#",
      "####...#....#..###..#..#.",
      "###..###.##...#####.#####",
      "#..###...##.####..##.##.#",
      "#.######.####...#####.##.",
      "........##.#....#...#.##.",
      "#######.###.###.#.#.#...#",
      "#.....#.#..#.#.##...#...#",
      "#.###.#.#.##.#.######...#",
      "#.###.#.#...##...##....##",
      "#.###.#..#.#.#..#...#####",
      "#.....#....###...####.###",
      "#######.#..###.##....#..#",
    ]);
  });

  it("grows with its text and draws a finder in three corners and a timing line", () => {
    const small = qrModules("https://a.ts.net");
    const large = qrModules(`https://machine.tailnet.ts.net/${"x".repeat(150)}`);
    expect(large.length).toBeGreaterThan(small.length);
    const last = large.length - 7;
    for (const [x, y] of [[0, 0], [last, 0], [0, last]]) {
      expect(draw(large.slice(y, y + 7).map((row) => row.slice(x, x + 7)))).toEqual([
        "#######", "#.....#", "#.###.#", "#.###.#", "#.###.#", "#.....#", "#######",
      ]);
    }
    expect(large[6].slice(8, last - 1).every((dark, i) => dark === (i % 2 === 0))).toBe(true);
  });

  it("is the same for the same text", () => {
    expect(qrModules("https://a.ts.net")).toEqual(qrModules("https://a.ts.net"));
  });

  it("refuses text longer than the largest version holds", () => {
    expect(() => qrModules("x".repeat(300))).toThrow(RangeError);
  });
});

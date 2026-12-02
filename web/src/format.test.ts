// Sizes and counts as the Usage view shows them, a CI Run's duration and
// a short commit. Real calls are too small to reach the big units, and
// real runs too short to reach hours, so those are checked here, with
// the Managed Factory failed row's detail.
import { describe, expect, it } from "vitest";
import type { NeedsMeRow } from "./api/types";
import { REASON_LABEL, bytes, count, rowDetail, runDuration, shortCommit } from "./format";

describe("bytes", () => {
  it("counts bytes under 1 KB, then KB, then MB, then GB, to one decimal place", () => {
    expect(bytes(300)).toBe("300 B");
    expect(bytes(1_023)).toBe("1023 B");
    expect(bytes(1_024)).toBe("1.0 KB");
    expect(bytes(2_048)).toBe("2.0 KB");
    expect(bytes(23_986)).toBe("23.4 KB");
    expect(bytes(6_000_000)).toBe("5.7 MB");
    // A Postgres Store's size on the Storage tab.
    expect(bytes(1_073_741_823)).toBe("1024.0 MB");
    expect(bytes(1_073_741_824)).toBe("1.0 GB");
    expect(bytes(5_000_000_000)).toBe("4.7 GB");
  });
});

describe("count", () => {
  it("separates thousands", () => {
    expect(count(3)).toBe("3");
    expect(count(1_200)).toBe("1,200");
    expect(count(2_000_000)).toBe("2,000,000");
  });
});

describe("shortCommit", () => {
  it("is a commit's first 7 characters", () => {
    expect(shortCommit("abc1234567890")).toBe("abc1234");
  });

  it("leaves a commit of 7 characters or fewer whole", () => {
    expect(shortCommit("abc1234")).toBe("abc1234");
    expect(shortCommit("abc")).toBe("abc");
    expect(shortCommit("")).toBe("");
  });
});

describe("runDuration", () => {
  const now = new Date("2026-03-01T12:00:00Z");
  const running = (started: string) => ({ status: "in_progress" as const, started });

  it("is a dash before the run starts", () => {
    expect(runDuration({ status: "queued" }, now)).toBe("–");
  });

  it("counts seconds, then minutes and seconds, then hours and minutes", () => {
    expect(runDuration(running("2026-03-01T11:59:15Z"), now)).toBe("45s");
    expect(runDuration(running("2026-03-01T11:56:48Z"), now)).toBe("3m 12s");
    expect(runDuration(running("2026-03-01T10:55:00Z"), now)).toBe("1h 5m");
  });

  it("ends a finished run at its finish, and a running one now", () => {
    expect(runDuration({ status: "completed", started: "2026-03-01T11:50:00Z", finished: "2026-03-01T11:53:12Z" }, now)).toBe("3m 12s");
    expect(runDuration(running("2026-03-01T11:50:00Z"), now)).toBe("10m 0s");
  });

  it("never goes below nothing", () => {
    expect(runDuration(running("2026-03-01T12:00:30Z"), now)).toBe("0s");
  });
});

describe("rowDetail of Managed Factory failed", () => {
  const row = (failed?: NeedsMeRow["managed_factory_failed"]): NeedsMeRow => ({
    project: "acme", id: "", title: "Managed Factory failed", state: "Ready", reason: "managed_factory_failed",
    since: "2026-03-01T12:00:00Z", focus_item: false, managed_factory_failed: failed,
  });

  it("names the host and the reason", () => {
    const detail = rowDetail(new Date(), row({ reason: "harness not found", host: "laptop", action: "start_managed_factory" }));
    expect(detail).toBe("On laptop: harness not found");
  });

  it("says it failed when the row carries no detail", () => {
    expect(rowDetail(new Date(), row())).toBe("The Managed Factory failed");
  });

  it("is labelled Managed Factory failed", () => {
    expect(REASON_LABEL.managed_factory_failed).toBe("Managed Factory failed");
  });
});

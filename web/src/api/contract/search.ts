import { beforeEach, expect, it } from "vitest";
import type { Driver } from "../driver";

export function searchContract(driver: () => Driver) {
  let d: Driver;
  beforeEach(() => {
    d = driver();
  });

  // ---- Search (Spec code-central-1387) ----

  it("finds a Ticket by its number, as an Exact Hit, and by its title's words", async () => {
    await d.createProject("acme", "Acme");
    const id = await d.createTicket("acme", "Login page", "Ready");
    const hits = async (query: string) => (await d.api.search("acme", query)).hits.map((h) => [h.id, h.exact, h.field]);

    // The Indexer re-reads a write in the background, so the search may
    // come before it.
    await expect.poll(() => hits("login")).toEqual([[id, false, "title"]]);
    expect(await hits(id.split("-").pop()!)).toEqual([[id, true, "id"]]);
    expect(await hits("zebra")).toEqual([]);
  });
}

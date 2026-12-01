// The Managed Factory failed Needs Me item (Spec code-central-1368): a
// Project's own item with no Ticket, naming the reason and the host, with a
// Start action. On the WASM Core.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, WORLD_HOST } from "../api/core/core";
import { rowDetail } from "../format";
import { allClear, focus, renderApp, scenario, settle } from "../worldTesting";

const reason = "claude isn't installed on this host";

async function world(host = WORLD_HOST) {
  const w = await newWorld();
  await allClear(w);
  await scenario(w).project("acme", "Acme");
  await w.api.setManagedFactory("acme", { host, path: "/work/acme" });
  w.failManagedFactory("acme", reason);
  return w;
}

const failedRows = async (w: Awaited<ReturnType<typeof world>>) =>
  (await w.api.needsMe()).groups.flatMap((g) => g.tickets).filter((r) => r.reason === "managed_factory_failed");

describe("Managed Factory failed", () => {
  it("is a Needs Me row with the host and the reason", async () => {
    const [row] = await failedRows(await world());

    expect(row.title).toBe("Managed Factory failed");
    expect(rowDetail(new Date(), row)).toBe(`On ${WORLD_HOST}: ${reason}`);
  });

  it("is a Focus Item with the reason, the host and a Start action", async () => {
    await renderApp(await world());

    const item = within(focus()).getByRole("article", { name: "Focus Item" });
    expect(within(item).getByText("Focus: Managed Factory failed")).toBeInTheDocument();
    const panel = within(item).getByRole("region", { name: "Managed Factory failed" });
    expect(panel).toHaveTextContent(reason);
    expect(panel).toHaveTextContent(WORLD_HOST);
    expect(within(panel).getByRole("button", { name: "Start" })).toBeEnabled();
  });

  it("starts the Managed Factory, and the item clears", async () => {
    const w = await world();
    await renderApp(w);

    await userEvent.click(within(focus()).getByRole("button", { name: "Start" }));
    await settle(w);

    expect(w.calls).toContain("startManagedFactory");
    expect(await failedRows(w)).toEqual([]);
    expect(within(focus()).queryByRole("region", { name: "Managed Factory failed" })).not.toBeInTheDocument();
  });

  it("shows why Start was refused, and the item stays", async () => {
    const w = await world("desktop");
    await renderApp(w);

    await userEvent.click(within(focus()).getByRole("button", { name: "Start" }));
    await settle(w);

    expect(within(screen.getByRole("region", { name: "Managed Factory failed" })).getByRole("alert")).toBeInTheDocument();
    expect(await failedRows(w)).toHaveLength(1);
  });
});

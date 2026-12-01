// The Harness Name a Factory reports on its Heartbeat, as the UI uses it
// in Chat's "Ask …", the model pickers' "…'s default" and the Resume
// Command fallback: Claude Code's, Copilot CLI's, and neutral wording when
// no Factory reports one. On the WASM Core.
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { newWorld } from "./api/core/core";
import type { FactoryStatusView, FactoryView } from "./api/types";
import { ChatPopup } from "./chat/ChatPopup";
import { conversation, human } from "./chat/chatFixtures";
import { harnessName } from "./harness";
import { renderApp, scenario } from "./worldTesting";

const cases = [
  { reported: "Claude Code", shown: "Claude Code" },
  { reported: "Copilot CLI", shown: "Copilot CLI" },
  { reported: undefined, shown: "the agent" },
] as const;

async function acmeWith(reported: string | undefined) {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  if (reported) await s.harness("acme", reported);
  else await s.reportHeartbeat("acme", { factory: "code-central-factory", host: "laptop", state: "online", interval_seconds: 30 });
  return { w, s };
}

describe.each(cases)("a Heartbeat reporting $reported", ({ reported, shown }) => {
  it("names the Harness in Chat's prompt", () => {
    render(
      <ChatPopup
        project="Acme"
        harnessName={shown}
        conversation={conversation([human("hi")].slice(0, 0))}
        chatAvailable
        chatRow={{ model: "", effort: "" }}
        reported={{ effort_levels: [], aliases: [], model_ids: [], model_flag: "", effort_flag: "" }}
        onSend={() => {}}
        onStop={() => {}}
        onStart={() => {}}
        onClose={() => {}}
      />,
    );
    expect(screen.getByText(`Ask ${shown} about Acme.`)).toBeInTheDocument();
  });

  it("names the Harness in the Models section's defaults", async () => {
    const { w } = await acmeWith(reported);
    await renderApp(w, "/?view=project-options&project=acme");
    const models = within(screen.getByRole("main", { name: "Project Options" })).getByRole("group", { name: "Models" });
    expect(within(models).getByLabelText("Model for the Project default")).toHaveAttribute("placeholder", `Default (${shown}'s default)`);
  });

  it("falls back to claude --resume only for Claude Code", async () => {
    const { w, s } = await acmeWith(reported);
    const id = await s.ticket("acme", { title: "Wire the API" });
    await s.agent(`${s.projectPath("acme")}/claim`, { ticket: id, session_id: "sess-42", factory: "code-central-factory", host: "laptop" });
    await w.api.act("acme", id, "stop", {});
    await renderApp(w, `/?view=inbox&ticket=${id}`);
    const panel = screen.getByRole("region", { name: "Stopped Claim" });
    if (shown === "Claude Code") expect(within(panel).getByText("claude --resume sess-42")).toBeInTheDocument();
    else expect(panel).toHaveTextContent(`No Resume Command is recorded, and ${shown} has no known way to resume session sess-42.`);
  });
});

describe("harnessName", () => {
  const factory = (status: "online" | "offline", harness_name?: string) =>
    ({ name: "f", host: "h", status, note: "", last_heartbeat: "", interval_seconds: 30, chat: false, harness_name }) as FactoryView;
  const reporting = (...factories: FactoryView[]) => ({ status: "online", factories }) as FactoryStatusView;

  it("is neutral without a Factory, or when the Factories disagree", () => {
    expect(harnessName(undefined)).toBe("the agent");
    expect(harnessName(reporting(factory("online", "Claude Code"), factory("online", "Copilot CLI")))).toBe("the agent");
  });

  it("prefers the Factories that are up, and falls back to Offline ones when none is", () => {
    expect(harnessName(reporting(factory("online", "Copilot CLI"), factory("offline", "Claude Code")))).toBe("Copilot CLI");
    expect(harnessName(reporting(factory("offline", "Claude Code")))).toBe("Claude Code");
  });
});

// Focus Mode on the phone (Spec code-central-1446): the real App on a WASM
// Core world at phone width. The head holds the title, the count and
// + New ▾, with the Project picker button under them; a Round is answered
// by tapping; every Focus Item renders and is cleared by touch, or, when
// its fix needs the laptop, shown as it is and skipped.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, type World } from "../api/core/core";
import type { Scenario } from "../api/scenario";
import { atPhoneWidth } from "../phone/phoneLayoutTesting";
import { acme, allClearOn, focus, renderApp, scenario, settle, waiting } from "./worldTesting";

const head = () => within(focus()).getByRole("banner");
const item = () => within(focus()).getByRole("article", { name: "Focus Item" });
const projectButton = () => within(head()).getByRole("button", { name: /^Project: / });
const params = () => new URLSearchParams(window.location.search);

async function tap(w: World, el: HTMLElement) {
  await userEvent.click(el);
  await settle(w);
}

// onPhone opens w's Focus Mode at url on a phone-sized screen.
async function onPhone(w: World, url = "/?view=focus") {
  atPhoneWidth();
  await renderApp(w, url);
}

describe("Focus Mode's head on the phone", () => {
  it("holds the title, the count and + New ▾, and no Exit", async () => {
    const { w } = await waiting();
    await onPhone(w, "/?view=focus&project=acme");
    expect(within(head()).getByRole("heading", { level: 1, name: "Focus" })).toBeInTheDocument();
    expect(within(head()).getByText("3 left")).toBeInTheDocument();
    expect(within(head()).getByRole("button", { name: "New requirement" })).toBeInTheDocument();
    expect(within(head()).queryByRole("button", { name: "Exit" })).toBeNull();
  });

  it("names the Project in scope on the Project picker button", async () => {
    const { w } = await waiting();
    await onPhone(w, "/?view=focus&project=acme");
    expect(projectButton()).toHaveAccessibleName("Project: Acme");
  });

  it("says All Projects on the Project picker button with none in scope", async () => {
    const { w, s } = await waiting();
    await s.project("beta", "Beta");
    await onPhone(w);
    expect(projectButton()).toHaveAccessibleName("Project: All Projects");
  });

  it("opens the Project picker popup from the button, and scopes Focus Mode to the Project chosen", async () => {
    const { w, s } = await waiting();
    await s.project("beta", "Beta");
    await onPhone(w, "/?view=focus&project=acme");
    await tap(w, projectButton());
    const popup = screen.getByRole("dialog", { name: "Choose a Project" });
    await tap(w, within(within(popup).getByRole("listbox")).getByRole("option", { name: /Beta/ }));
    expect(params().get("project")).toBe("beta");
    expect(screen.queryByRole("dialog", { name: "Choose a Project" })).toBeNull();
    expect(projectButton()).toHaveAccessibleName("Project: Beta");
  });

  it("offers no All Projects while there is a Sole Project", async () => {
    const { w } = await waiting();
    await onPhone(w);
    expect(projectButton()).toHaveAccessibleName("Project: Acme");
    await tap(w, projectButton());
    const options = within(screen.getByRole("listbox", { name: "Projects" })).getAllByRole("option");
    expect(options.map((o) => o.textContent)).not.toContainEqual(expect.stringContaining("All Projects"));
  });

  it("is the laptop's above the breakpoint: the Project's name and Exit, no Project picker button", async () => {
    const { w } = await waiting();
    await renderApp(w, "/?view=focus&project=acme");
    expect(head()).toHaveTextContent("Acme acme");
    expect(within(head()).getByRole("button", { name: "Exit" })).toBeInTheDocument();
    expect(within(head()).queryByRole("button", { name: /^Project: / })).toBeNull();
  });
});

describe("a Round on the phone", () => {
  it("has Answer, Dismiss, Prototype this and Skip, and answers by tapping", async () => {
    const { w } = await waiting();
    await onPhone(w);
    const question = within(item()).getByRole("region", { name: "Question" });
    for (const name of ["Answer", "Dismiss", "Prototype this", "Skip"]) {
      expect(within(question).getByRole("button", { name })).toBeInTheDocument();
    }
    await tap(w, within(question).getByRole("button", { name: "Answer" }));
    expect(w.actions()).toEqual(["answer"]);
  });

  it("fills the box with Prototype this, and skips the Question with Skip", async () => {
    const { w } = await waiting();
    await onPhone(w);
    await tap(w, within(item()).getByRole("button", { name: "Prototype this" }));
    expect(within(item()).getByRole("textbox")).toHaveValue("Prototype this: ");
    await tap(w, within(item()).getByRole("button", { name: "Skip" }));
    expect(within(item()).getByRole("heading", { level: 2, name: "Flaky build" })).toBeInTheDocument();
  });
});

// focusOn is a world whose only Focus Item seed makes, on a phone-sized
// screen, with a second Project so All Projects stays offered.
async function focusOn(seed: (s: Scenario, w: World) => Promise<unknown>) {
  const w = await newWorld();
  await allClearOn(w);
  const s = scenario(w);
  await s.project("acme", "Acme");
  await s.project("spare", "Spare");
  await seed(s, w);
  await onPhone(w);
  return w;
}

const ISSUE = { integration: "github", id: "acme/web#7", url: "https://github.com/acme/web/issues/7" };

async function stopped(s: Scenario, w: World) {
  await s.harness("acme");
  const id = await s.ticket("acme", { title: "Wire the API" });
  await s.agent(`${s.projectPath("acme")}/claim`, { ticket: id, session_id: "sess-42", factory: "code-central-factory", host: "laptop" });
  await w.api.act("acme", id, "stop", {});
}

describe("Focus Items cleared by touch on the phone", () => {
  it("Accepts an In Review Ticket", async () => {
    const w = await focusOn((s) => s.ticket("acme", { title: "Login page", state: "In Review" }));
    await tap(w, within(item()).getByRole("button", { name: "Accept" }));
    expect(w.actions()).toEqual(["accept"]);
  });

  it("Sends a To merge Ticket back with its note", async () => {
    const w = await focusOn(async (s) => {
      await s.human(`${s.projectPath("acme")}/set_landing_method`, { method: "branch", push: false, remote: "origin", land_per_spec: false });
      await s.ticket("acme", { title: "Login page", state: "Accepted" });
    });
    await userEvent.type(within(item()).getByLabelText(/Note for the fix/), "Rename it");
    await tap(w, within(item()).getByRole("button", { name: "Send back to fix" }));
    expect(w.actions()).toEqual(["send_back"]);
  });

  it("triages an Incoming Issue", async () => {
    const w = await focusOn(async (s, w) => {
      const on = await w.api.setGitHubIssues("acme", { on: true, repositories: ["acme/web"], label: "", new_issues_need_me: true });
      await s.incomingIssue("acme", on.github_issues.spec!, "Login is broken", ISSUE);
    });
    await tap(w, within(item()).getByRole("button", { name: "Keep as Draft" }));
    expect(w.calls).toContain("keep_as_draft");
  });

  it("Resumes a Stopped Claim", async () => {
    const w = await focusOn(stopped);
    await tap(w, within(item()).getByRole("button", { name: "Resume" }));
    expect(w.actions()).toEqual(["stop", "resume"]);
  });

  it("Cancels a Failed Ticket", async () => {
    const w = await focusOn((s) => s.ticket("acme", { title: "Flaky build", state: "Failed" }));
    await tap(w, within(item()).getByRole("button", { name: "Cancel" }));
    expect(w.actions()).toEqual(["cancel"]);
  });
});

describe("Focus Items whose fix needs the laptop, on the phone", () => {
  it.each([
    ["Resume or release", (s: Scenario) => s.ticket("acme", { title: "Pick a colour", state: "Answered" })],
    ["Base diverged", (s: Scenario) => s.base("acme", "diverged")],
    [
      "Repository missing",
      async (s: Scenario, w: World) => {
        await w.api.addRepository("acme", { name: "web", clone_url: "git@github.com:acme/web.git" });
        await s.clones("acme", [
          { name: "acme", path: "/src/acme", state: "ready" },
          { name: "web", path: "/src/web", state: "missing", problem: "/src/web isn't a git repository" },
        ]);
      },
    ],
  ])("shows %s as it is, and skips it", async (region, seed) => {
    const w = await focusOn(seed);
    expect(within(item()).getByRole("region", { name: region })).toBeInTheDocument();
    await tap(w, within(item()).getByRole("button", { name: "Skip" }));
    expect(screen.getByRole("region", { name: "Only skipped Focus Items left" })).toBeInTheDocument();
  });
});

describe("Focus Mode's queue on the phone", () => {
  it("goes through the Focus Items as on the laptop", async () => {
    const { w } = await acme();
    await allClearOn(w);
    await scenario(w).ticket("acme", { title: "Login page", state: "In Review" });
    await onPhone(w);
    expect(within(item()).getByRole("heading", { level: 2, name: "Login page" })).toBeInTheDocument();
  });
});

// Helpers for the e2e tests of long titles: LONG_TITLE and clampedLines also
// serve the popup and Focus Item headings. seedLongEntries seeds the Activity
// Dashboard's entries, in the Project acme: an In Progress Ticket and a running CI Run, each with a
// title long enough to need more than two lines at any width, and an In
// Progress Stage Ticket. Each In Progress entry has a Session Event.
import type { Locator } from "playwright-core";
import type { Service } from "./serve";

const SENTENCE = "Rework the sign-up page so that a new customer can pick a plan, enter their billing details and confirm their email address without leaving it";
export const LONG_TITLE = [SENTENCE, SENTENCE, SENTENCE].join(", and ");
export const LONG_RUN_NAME = Array(6).fill("Continuous integration of every package with the browser tests, the type checks and the linter").join(", then ");

// clampedLines is how many line-heights the element is tall, and whether
// more text than shows is clipped.
export const clampedLines = (title: Locator) =>
  title.evaluate((el) => ({
    lines: Math.round(el.getBoundingClientRect().height / parseFloat(getComputedStyle(el).lineHeight)),
    clipped: el.scrollHeight > el.clientHeight,
  }));

export async function seedLongEntries(svc: Service) {
  const spec: string = (await svc.agent("/api/p/acme/create_spec", { title: "Sign-up", body: "" })).id;
  const create = async (title: string): Promise<string> => (await svc.agent("/api/p/acme/create_ticket", { spec, title, state: "Ready" })).id;

  const work = async (ticket: string, session_id: string) => {
    await svc.agent("/api/p/acme/claim", { ticket, session_id });
    await svc.agent("/api/session-events", {
      session_id,
      events: [{ time: new Date().toISOString(), kind: "tool_call", tool: "Read", text: "Read: web/src/SignUp.tsx" }],
    });
  };
  await work(await create(LONG_TITLE), "e2e-long-working");
  const stage = (await svc.agent("/api/p/acme/submit_requirement", { text: "Let people sign up" })).stages[0].id;
  await work(stage, "e2e-long-stage");

  const pushed = await create("Theme toggle");
  const n = pushed.split("-").pop();
  const { claim_id } = await svc.agent("/api/p/acme/claim", { ticket: pushed, session_id: "e2e-long-pushed" });
  await svc.agent(`/api/p/acme/tickets/${n}/finish`, { claim_id, summary: "Done.", branch: pushed, commit: "abc" });
  await svc.human(`/api/p/acme/tickets/${n}/accept`, {});
  await svc.human("/api/p/acme/set_landing_method", { method: "merge", push: true, remote: "origin" });
  await svc.human("/api/p/acme/set_ci_tracking", { tracking: true, provider: "github_actions", repository: "acme/web", ignored_workflows: [] });
  await svc.agent(`/api/p/acme/tickets/${n}/report_pushed_commit`, { commit: "abc1234567" });
  await svc.agent("/api/p/acme/report_ci_runs", {
    runs: [
      {
        id: 1,
        attempt: 1,
        workflow: "ci.yml",
        name: LONG_RUN_NAME,
        branch: "main",
        commit: "abc1234567",
        status: "in_progress",
        started: new Date().toISOString(),
        url: "https://github.com/acme/web/actions/runs/1",
        jobs: [],
        ticket: pushed,
      },
    ],
  });
}

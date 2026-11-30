import type { FactoryStatus } from "./api/types";

const NEUTRAL = "the agent";
const CLAUDE_CODE = "Claude Code";

// harnessName is what the Project's Factories call their Harness, when
// the Factories that are up (or, with none up, all of them) agree on one;
// neutral wording stands in otherwise, so the UI never names the wrong agent.
export function harnessName(status?: FactoryStatus): string {
  const named = (status?.factories ?? []).filter((f) => f.harness_name);
  const up = named.filter((f) => f.status !== "offline");
  const names = new Set((up.length ? up : named).map((f) => f.harness_name));
  return names.size === 1 ? [...names][0]! : NEUTRAL;
}

// harnessDefault stands for a model or effort left unset, so the session
// ran on the Harness's own default.
export const harnessDefault = (name: string) => `${name}'s default`;

// resumeFallback is the command that brings a session back when none was
// recorded: only Claude Code's is known.
export const resumeFallback = (name: string, session: string) => (name === CLAUDE_CODE ? `claude --resume ${session}` : undefined);

// The Managed Factory settings form as typed, and its conversion to and from
// the settings the Core stores.
import type { ManagedFactorySettings, ManagedFactoryView } from "../api/types";
import { joinHarnessArgs, splitHarnessArgs } from "./harnessArgs";

export const HARNESSES = ["claude", "copilot"] as const;
export const MIN_POLL_SECONDS = 5;
const DEFAULT_POLL_SECONDS = 30;

// ManagedFactoryDraft is the settings form as typed: every field text or a
// switch, and Harness Args one line.
export interface ManagedFactoryDraft {
  host: string;
  path: string;
  autoStart: boolean;
  harness: string;
  model: string;
  effort: string;
  bypassPermissions: boolean;
  noChat: boolean;
  poll: string;
  verbose: boolean;
  harnessArgs: string;
}

// draftOf is the form for the stored settings, or a new Managed Factory on
// the service's host with the defaults.
export const draftOf = (m: ManagedFactoryView | undefined, serviceHost: string): ManagedFactoryDraft => ({
  host: m?.host ?? serviceHost,
  path: m?.path ?? "",
  autoStart: m?.auto_start ?? true,
  harness: m?.harness ?? HARNESSES[0],
  model: m?.model ?? "",
  effort: m?.effort ?? "",
  bypassPermissions: m?.bypass_permissions ?? false,
  noChat: m?.no_chat ?? false,
  poll: String(m?.poll_seconds ?? DEFAULT_POLL_SECONDS),
  verbose: m?.verbose ?? false,
  harnessArgs: joinHarnessArgs(m?.harness_args ?? []),
});

// settingsOf is what the draft saves, or why its Harness Args don't parse.
export function settingsOf(d: ManagedFactoryDraft): { settings: ManagedFactorySettings } | { problem: string } {
  try {
    return {
      settings: {
        host: d.host.trim(),
        path: d.path.trim(),
        auto_start: d.autoStart,
        harness: d.harness,
        model: d.model.trim(),
        effort: d.effort.trim(),
        bypass_permissions: d.bypassPermissions,
        no_chat: d.noChat,
        poll_seconds: Number(d.poll),
        verbose: d.verbose,
        harness_args: splitHarnessArgs(d.harnessArgs),
      },
    };
  } catch (e) {
    return { problem: e instanceof Error ? e.message : String(e) };
  }
}

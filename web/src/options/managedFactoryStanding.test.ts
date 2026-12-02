import { describe, expect, it } from "vitest";
import type { ManagedFactoryView } from "../api/types";
import { managedFactoryControls, managedFactoryStatusText } from "./managedFactoryStanding";

type Standing = Pick<ManagedFactoryView, "status" | "stop" | "service_host" | "failure" | "restarting">;

const stood = (over: Standing) => over;
const controls = (m: Standing) => {
  const { start, drain, forceStop } = managedFactoryControls(m);
  return [start && "Start", drain && "Drain", forceStop && "Force stop"].filter(Boolean);
};

describe("managedFactoryControls", () => {
  it.each([
    ["stopped, not running", stood({ status: "stopped" }), ["Start"]],
    ["failed", stood({ status: "failed", failure: { reason: "no clone", at: "" } }), ["Start"]],
    ["waiting for its service", stood({ status: "waiting" }), ["Start", "Drain", "Force stop"]],
    ["starting", stood({ status: "starting", service_host: "laptop" }), ["Drain", "Force stop"]],
    ["running", stood({ status: "running", service_host: "laptop" }), ["Drain", "Force stop"]],
    ["restarting", stood({ status: "restarting", service_host: "laptop" }), ["Drain", "Force stop"]],
    ["run by another service", stood({ status: "elsewhere", service_host: "desktop" }), ["Drain", "Force stop"]],
    ["draining", stood({ status: "stopped", stop: { kind: "drain", at: "" }, service_host: "laptop" }), ["Force stop"]],
    ["force stopped while its row is live", stood({ status: "stopped", stop: { kind: "force_stop", at: "" }, service_host: "laptop" }), []],
    ["stopped by a drain once its row is gone", stood({ status: "stopped", stop: { kind: "drain", at: "" } }), ["Start"]],
  ])("offers what applies when %s", (_, m, offered) => {
    expect(controls(m)).toEqual(offered);
  });

  it("says it is draining only while a drained row is live", () => {
    expect(managedFactoryControls(stood({ status: "stopped", stop: { kind: "drain", at: "" }, service_host: "laptop" })).draining).toBe(true);
    expect(managedFactoryControls(stood({ status: "stopped", stop: { kind: "drain", at: "" } })).draining).toBe(false);
  });
});

describe("managedFactoryStatusText", () => {
  it.each([
    [stood({ status: "stopped" }), "Stopped"],
    [stood({ status: "starting", service_host: "laptop" }), "Starting on laptop"],
    [stood({ status: "running", service_host: "laptop" }), "Running on laptop"],
    [stood({ status: "waiting" }), "Waiting for its service to start it"],
    [stood({ status: "elsewhere", service_host: "desktop" }), "Running on desktop"],
    [stood({ status: "stopped", stop: { kind: "drain", at: "" }, service_host: "laptop" }), "Draining on laptop"],
    [stood({ status: "failed", failure: { reason: "the clone is missing", at: "" } }), "Failed: the clone is missing"],
    [
      stood({ status: "restarting", service_host: "laptop", restarting: { restarts: 2, last_line: "panic: boom", next_start: "" } }),
      "Restarting on laptop after 2 crashes: panic: boom",
    ],
  ])("reads %j as %s", (m, text) => {
    expect(managedFactoryStatusText(m)).toBe(text);
  });
});

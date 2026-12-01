// The Permissions form in the Factories section of Project Options
// (code-central-1362): two lists of rules saved through set_permissions.
import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, type World } from "../api/core/core";
import { renderApp as renderAt, scenario, settle } from "../worldTesting";

const renderApp = (w: World) => renderAt(w, "/?view=project-options&project=acme");

const section = () => within(screen.getByRole("main", { name: "Project Options" })).getByRole("group", { name: "Factories" });
const allow = () => within(section()).getByRole("textbox", { name: "Allow" });
const deny = () => within(section()).getByRole("textbox", { name: "Deny" });
const save = () => within(section()).getByRole("button", { name: "Save permissions" });
const fresh = async () => {
  const w = await newWorld();
  await scenario(w).project("acme", "Acme");
  return w;
};
const permissions = async (w: World) => (await w.api.listProjects())[0].permissions;

describe("the Permissions form", () => {
  it("shows the defaults note and the applying lists while none are stored", async () => {
    const w = await fresh();
    const defaults = await permissions(w);
    await renderApp(w);

    expect(within(section()).getByText("Using the defaults")).toBeInTheDocument();
    expect(allow()).toHaveValue(defaults.allow.join("\n"));
    expect(within(section()).queryByRole("button", { name: "Use the defaults" })).not.toBeInTheDocument();
    expect(section()).toHaveTextContent("Check Commands and Code Central's own tools are always allowed");
  });

  it("saves both lists, one rule per line", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.clear(allow());
    await userEvent.type(allow(), "read{enter}write");
    await userEvent.clear(deny());
    await userEvent.type(deny(), "url(evil.example)");
    await userEvent.click(save());
    await settle(w);

    expect(w.calls).toContain("setPermissions");
    const saved = await permissions(w);
    expect(saved).toMatchObject({ allow: ["read", "write"], deny: ["url(evil.example)"], defaults: false });
    expect(within(section()).queryByText("Using the defaults")).not.toBeInTheDocument();
  });

  it("shows the service's reason against the list with the refused rule", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.clear(deny());
    await userEvent.type(deny(), "nonsense(x)");
    await userEvent.click(save());
    await settle(w);

    const alert = within(section()).getByRole("alert");
    expect(alert).toHaveTextContent("nonsense");
    expect(deny()).toHaveAccessibleDescription(alert.textContent!);
    expect(allow()).not.toHaveAccessibleDescription(alert.textContent!);
  });

  it("shows a refused allow rule against the allow list", async () => {
    const w = await fresh();
    await renderApp(w);

    await userEvent.type(allow(), "{enter}write(/etc/passwd)");
    await userEvent.click(save());
    await settle(w);

    const alert = within(section()).getByRole("alert");
    expect(allow()).toHaveAccessibleDescription(alert.textContent!);
    expect(deny()).not.toHaveAccessibleDescription(alert.textContent!);
  });

  it("clears the stored value with Use the defaults", async () => {
    const w = await fresh();
    await w.api.setPermissions("acme", { allow: ["read"], deny: [] });
    await renderApp(w);

    expect(within(section()).queryByText("Using the defaults")).not.toBeInTheDocument();
    await userEvent.click(within(section()).getByRole("button", { name: "Use the defaults" }));
    await settle(w);

    expect((await permissions(w)).defaults).toBe(true);
    expect(within(section()).getByText("Using the defaults")).toBeInTheDocument();
  });
});

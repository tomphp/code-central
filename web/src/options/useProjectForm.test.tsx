// The lifecycle every Project Options form shares (Spec code-central-1304):
// a minimal form on useProjectForm, saving the Check Command through its
// real operation on the WASM Core.
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { newWorld, type World } from "../api/core/core";
import type { ProjectView } from "../api/types";
import { useApi, useInbox } from "../live";
import { renderLive, scenario, settle } from "../worldTesting";
import { Refusal } from "./Refusal";
import { useProjectForm } from "./useProjectForm";

function CheckCommand({ project }: { project: ProjectView }) {
  const api = useApi();
  const form = useProjectForm({
    project,
    toDraft: (p) => ({ command: p.check_command }),
    toInput: (d) => d.command.trim(),
    save: (command) => api.setCheckCommand(project.key, command),
  });
  return (
    <form onSubmit={form.submit}>
      <label>
        Check Command
        <textarea
          value={form.draft.command}
          onChange={(e) => form.edit({ command: e.target.value })}
          {...form.invalid("check_command")}
        />
      </label>
      {form.error && <Refusal id={form.errorId} error={form.error} />}
      <button type="submit" disabled={!form.dirty}>
        Save
      </button>
      {form.saved && <span role="status">Saved</span>}
    </form>
  );
}

function Acme() {
  const project = useInbox().data?.projects.find((p) => p.key === "acme");
  return project ? <CheckCommand project={project} /> : null;
}

const command = () => screen.getByRole("textbox", { name: "Check Command" });
const saveButton = () => screen.getByRole("button", { name: "Save" });
const save = async (w: World) => {
  await userEvent.click(saveButton());
  await settle(w);
};
const fresh = async () => {
  const w = await newWorld();
  await scenario(w).project("acme", "Acme");
  await renderLive(w, <Acme />);
  return w;
};

describe("a Project Options form", () => {
  it("can't be saved until its draft changes what would be sent, and can't again once the change is undone", async () => {
    await fresh();
    expect(saveButton()).toBeDisabled();

    await userEvent.type(command(), "make");
    expect(saveButton()).toBeEnabled();

    await userEvent.clear(command());
    expect(saveButton()).toBeDisabled();
  });

  it("counts a draft as changed only when what it would send changes", async () => {
    await fresh();

    await userEvent.type(command(), "   ");
    expect(saveButton()).toBeDisabled();
  });

  it("saves through its operation, shows the saved value and Saved, and drops Saved on the next edit", async () => {
    const w = await fresh();

    await userEvent.type(command(), "  make check  ");
    await save(w);
    expect((await w.api.listProjects())[0].check_command).toBe("make check");
    expect(command()).toHaveValue("make check");
    expect(screen.getByRole("status")).toHaveTextContent("Saved");
    expect(saveButton()).toBeDisabled();

    await userEvent.type(command(), "s");
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });

  it("shows a Refusal against the field it names, keeps the draft, and clears it on the next edit", async () => {
    const w = await fresh();

    await userEvent.type(command(), "make{Enter}check");
    await save(w);
    expect(screen.getByRole("alert")).toHaveTextContent("a Check Command is one line, and this one holds a line break");
    expect(screen.getByRole("alert")).toHaveTextContent("give one shell command, such as npm run check, joining several with &&");
    expect(command()).toHaveAttribute("aria-invalid", "true");
    expect(command()).toHaveAccessibleDescription(/holds a line break/);
    expect(command()).toHaveValue("make\ncheck");
    expect((await w.api.listProjects())[0].check_command).toBe("");

    await userEvent.type(command(), "s");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(command()).not.toHaveAttribute("aria-invalid");
    expect(command()).not.toHaveAccessibleDescription();
  });

  it("follows the Project when it changes underneath an unedited draft", async () => {
    const w = await fresh();

    await w.api.setCheckCommand("acme", "make check");
    await settle(w);
    expect(command()).toHaveValue("make check");
    expect(saveButton()).toBeDisabled();
  });

  it("drops an edited draft when the Project changes underneath it", async () => {
    const w = await fresh();

    await userEvent.type(command(), "npm test");
    await w.api.setCheckCommand("acme", "make check");
    await settle(w);
    expect(command()).toHaveValue("make check");
    expect(saveButton()).toBeDisabled();
  });
});

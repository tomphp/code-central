import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { FactoryStatusName, ProjectRow } from "../api/types";
import { ProjectPickerPopup } from "./ProjectPickerPopup";

const project = (key: string, display_name: string, status: FactoryStatusName = "offline", archived = false) =>
  ({ key, display_name, archived, factory_status: { status, factories: [] } }) as unknown as ProjectRow;

const projects = [project("ch", "cherry"), project("ap", "Apple", "online"), project("ba", "banana"), project("old", "Old", "offline", true)];

function popup(props: Partial<Parameters<typeof ProjectPickerPopup>[0]> = {}) {
  const onChoose = vi.fn();
  const onClose = vi.fn();
  render(<ProjectPickerPopup projects={projects} onChoose={onChoose} onClose={onClose} {...props} />);
  return { onChoose, onClose };
}

const listbox = () => screen.getByRole("listbox", { name: "Projects" });
const choices = () => within(listbox()).queryAllByRole("option").map((o) => o.textContent?.replace("✓", ""));
const filter = () => screen.getByRole("combobox", { name: "Filter Projects" });
const activeName = () => document.getElementById(filter().getAttribute("aria-activedescendant") ?? "")?.textContent?.replace("✓", "");

describe("the Project picker popup", () => {
  it("lists All Projects, the current Projects by name, then the Archived ones under their heading, like the picker", () => {
    popup();
    expect(screen.getByRole("dialog", { name: "Choose a Project" })).toBeInTheDocument();
    expect(choices()).toEqual(["All Projects", "Apple", "banana", "cherry", "Old"]);
    expect(within(within(listbox()).getByRole("group", { name: "Archived" })).getByRole("option")).toHaveTextContent("Old");
  });

  it("marks each current Project with its Factory Status", () => {
    popup();
    expect(within(within(listbox()).getByRole("option", { name: /Apple/ })).getByRole("img")).toHaveAccessibleName("Factory Status: Online");
    expect(within(within(listbox()).getByRole("option", { name: /Old/ })).queryByRole("img")).toBeNull();
  });

  it("leaves All Projects out with a Sole Project", () => {
    popup({ value: "ap", withoutAll: true });
    expect(choices()).toEqual(["Apple", "banana", "cherry", "Old"]);
  });

  it("focuses the filter and starts on the current Project", () => {
    popup({ value: "ba" });
    expect(filter()).toHaveFocus();
    expect(activeName()).toBe("banana");
  });

  it("filters by name and key, case-insensitively, keeping the groups", async () => {
    popup();
    await userEvent.keyboard("AN");
    expect(choices()).toEqual(["banana"]);
    await userEvent.clear(filter());
    await userEvent.keyboard("OL");
    expect(choices()).toEqual(["Old"]);
    expect(within(listbox()).getByRole("group", { name: "Archived" })).toBeInTheDocument();
    await userEvent.clear(filter());
    await userEvent.keyboard("Ap");
    expect(choices()).toEqual(["Apple"]);
    await userEvent.clear(filter());
    await userEvent.keyboard("CH");
    expect(choices()).toEqual(["cherry"]);
  });

  it("says when nothing matches", async () => {
    popup();
    await userEvent.keyboard("zzz");
    expect(choices()).toEqual([]);
    expect(screen.getByText("No Projects match")).toBeInTheDocument();
  });

  it("moves with Up and Down within the filtered list and chooses with Enter", async () => {
    const { onChoose } = popup({ value: "ap" });
    await userEvent.keyboard("{ArrowDown}{ArrowDown}{ArrowDown}{ArrowDown}");
    expect(activeName()).toBe("Old");
    await userEvent.keyboard("{ArrowUp}{Enter}");
    expect(onChoose).toHaveBeenCalledWith("ch");
  });

  it("chooses All Projects as no Project", async () => {
    const { onChoose } = popup({ value: "ap" });
    await userEvent.keyboard("{ArrowUp}{Enter}");
    expect(onChoose).toHaveBeenCalledWith(undefined);
  });

  it("chooses the first match once filtered", async () => {
    const { onChoose } = popup({ value: "ap" });
    await userEvent.keyboard("ban{Enter}");
    expect(onChoose).toHaveBeenCalledWith("ba");
  });

  it("just closes when the current Project is chosen", async () => {
    const { onChoose, onClose } = popup({ value: "ap" });
    await userEvent.keyboard("{Enter}");
    expect(onChoose).not.toHaveBeenCalled();
    expect(onClose).toHaveBeenCalled();
  });

  it("chooses on a click", async () => {
    const { onChoose } = popup();
    await userEvent.click(within(listbox()).getByRole("option", { name: /banana/ }));
    expect(onChoose).toHaveBeenCalledWith("ba");
  });

  it("closes on Escape without choosing", async () => {
    const { onChoose, onClose } = popup();
    await userEvent.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalled();
    expect(onChoose).not.toHaveBeenCalled();
  });
});

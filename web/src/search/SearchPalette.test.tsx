// The search palette over the real search operation on a WASM Core world.
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { expect, it } from "vitest";
import { numberOf } from "../api/api";
import { newWorld } from "../api/core/core";
import { ApiError } from "../api/types";
import { renderApp, scenario, settle } from "../worldTesting";

const palette = () => screen.getByRole("dialog", { name: "Search" });
const results = () => within(palette()).queryAllByRole("option");

async function acme() {
  const w = await newWorld();
  const s = scenario(w);
  await s.project("acme", "Acme");
  const login = await s.ticket("acme", { title: "Login page", description: "A form for the password" });
  const colours = await s.ticket("acme", { title: "Pick a colour", description: "Red or blue" });
  return { w, s, login, colours };
}

it("opens from the header's search box, / and Cmd/Ctrl-K, and closes on Escape", async () => {
  const { w } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();

  await user.click(screen.getByRole("button", { name: "Search" }));
  expect(within(palette()).getByRole("combobox", { name: "Search" })).toHaveFocus();
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull();

  await user.keyboard("/");
  expect(within(palette()).getByRole("combobox", { name: "Search" })).toHaveValue("");
  await user.keyboard("{Escape}");

  await user.keyboard("{Meta>}k{/Meta}");
  expect(palette()).toBeInTheDocument();
  await user.keyboard("{Escape}");

  await user.keyboard("{Control>}k{/Control}");
  expect(palette()).toBeInTheDocument();
});

it("leaves / to a text field that has focus", async () => {
  const { w } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  const field = document.createElement("input");
  document.body.append(field);
  field.focus();

  await user.keyboard("/");
  expect(field).toHaveValue("/");
  expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull();
  field.remove();
});

it("shows the Hits live with their kind, ID, title, State, Spec, field and highlighted snippet", async () => {
  const { w, login } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  expect(results()).toEqual([]);

  await user.keyboard("password");
  // waits: the palette searches once its debounce elapses
  const row = await within(palette()).findByRole("option", { name: new RegExp(login) });
  expect(row).toHaveTextContent("Ticket");
  expect(row).toHaveTextContent("Login page");
  expect(row).toHaveTextContent("Ready");
  expect(row).toHaveTextContent("A Spec");
  expect(row).toHaveTextContent("description");
  expect(within(row).getByText("password", { selector: "mark" })).toBeInTheDocument();
  expect(results()).toHaveLength(1);
});

it("moves the selection with Up and Down and opens the selected Hit on Enter", async () => {
  const { w, login, colours } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard("page colour");
  // waits: the palette searches once its debounce elapses
  await within(palette()).findByRole("option", { name: new RegExp(login) });
  within(palette()).getByRole("option", { name: new RegExp(colours) });
  const [first, second] = results();
  expect(first).toHaveAttribute("aria-selected", "true");

  await user.keyboard("{ArrowDown}");
  expect(second).toHaveAttribute("aria-selected", "true");
  await user.keyboard("{ArrowDown}");
  expect(second).toHaveAttribute("aria-selected", "true");
  await user.keyboard("{ArrowUp}");
  expect(first).toHaveAttribute("aria-selected", "true");
  await user.keyboard("{ArrowDown}{Enter}");

  expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull();
  const [opened, title] = second.textContent!.includes(login) ? [login, "Login page"] : [colours, "Pick a colour"];
  expect(new URL(window.location.href).searchParams.get("ticket")).toBe(opened);
  await settle(w);
  expect(screen.getByRole("complementary", { name: "Ticket" })).toHaveTextContent(title);
});

it("opens an Exact ID on Enter at once, before any results render", async () => {
  const { w, colours } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard(`${numberOf(colours)}{Enter}`);

  expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull();
  await settle(w);
  expect(screen.getByRole("complementary", { name: "Ticket" })).toHaveTextContent("Pick a colour");
  expect(new URL(window.location.href).searchParams.get("ticket")).toBe(colours);
});

it("opens a full ID at once under All Projects, whatever its case", async () => {
  const { w, s, colours } = await acme();
  await s.project("zeta", "Zeta");
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard(`${colours.toUpperCase()}{Enter}`);

  expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull();
  expect(new URL(window.location.href).searchParams.get("ticket")).toBe(colours);
});

it("opens the first Hit when Enter comes before the Hits do", async () => {
  const { w } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard("colour{Enter}");
  expect(palette()).toBeInTheDocument();

  // waits: the palette searches once its debounce elapses
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Search" })).toBeNull());
  await settle(w);
  expect(screen.getByRole("complementary", { name: "Ticket" })).toHaveTextContent("Pick a colour");
});

it("finds a Ticket by the words of a comment on it", async () => {
  const { w, s, login } = await acme();
  await s.call("agent", "POST", `/api/p/acme/tickets/${numberOf(login)}/comment`, { body: "Mind the wombat migration" });
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard("wombat");

  // waits: the palette searches once its debounce elapses
  const row = await within(palette()).findByRole("option", { name: new RegExp(login) });
  expect(row).toHaveTextContent("comment");
});

it("says when nothing matches", async () => {
  const { w } = await acme();
  await renderApp(w, "/?view=inbox");
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard("zebra");

  // waits: the palette searches once its debounce elapses
  expect(await within(palette()).findByText("No Specs or Tickets match")).toBeInTheDocument();
  await user.clear(within(palette()).getByRole("combobox", { name: "Search" }));
  expect(within(palette()).queryByText("No Specs or Tickets match")).toBeNull();
});

it("says while the Search Index is still building and retries until it is built", async () => {
  const { w, login } = await acme();
  let building = 1;
  const api = {
    ...w.api,
    search: (project: string, query: string) =>
      building-- > 0 ? Promise.reject(new ApiError(503, "index_building", "building")) : w.api.search(project, query),
  };
  await renderApp(w, "/?view=inbox", api);
  const user = userEvent.setup();
  await user.keyboard("/");
  await user.keyboard("password");

  // waits: the palette searches once its debounce elapses
  expect(await within(palette()).findByText("The Search Index is still building")).toBeInTheDocument();
  // waits: the palette retries once its debounce elapses again
  expect(await within(palette()).findByRole("option", { name: new RegExp(login) })).toBeInTheDocument();
  expect(within(palette()).queryByText("The Search Index is still building")).toBeNull();
});

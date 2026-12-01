// The Ticket detail's Model and effort (Spec code-central-301): the
// model and effort the Ticket's next turn runs with, each with where it
// comes from, and pickers that set or clear the Ticket's model and effort
// Tags.
import { useId, useState, type FormEvent } from "react";
import { EFFORT_LEVELS, type ChoiceValue, type ReportedModels, type TicketView } from "../api/types";
import { harnessDefault } from "../harness";
import { effortOptions, modelSuggestions, ModelSuggestions } from "../modelPickers";
import { useAct } from "./useAct";
import { Button } from "../controls/Button";
import { Select } from "../controls/Select";
import { useApi, useHarnessName } from "../live";

// NO_REPORT stands in for the Reported Models until the Project is read:
// the seeded levels, nothing to suggest and no Factory flags.
const NO_REPORT: ReportedModels = { effort_levels: EFFORT_LEVELS, aliases: [], model_ids: [], model_flag: "", effort_flag: "" };

// applied is what a value's line says: the value and its source. A value
// Code Central leaves unset falls to the Factory's flag, if it reported
// one, and else to the Harness's default.
function applied(v: ChoiceValue, flag: string, harness: string): string {
  switch (v.source) {
    case "ticket_tag":
      return `${v.value} (Ticket Tag)`;
    case "project_kind":
      return `${v.value} (the Project's ${v.kind} row)`;
    case "project_default":
      return `${v.value} (Project default)`;
    case "none":
      return flag ? `${flag} (Factory flag)` : harnessDefault(harness);
  }
}

export interface ModelChoiceProps {
  project: string;
  ticket: TicketView;
  // reported is the Project's Reported Models, once read.
  reported?: ReportedModels;
}

// ModelChoice shows the Ticket's Model Choice, from the UI's Ticket read,
// with a picker for each Tag: the model is free text suggesting the
// Reported Models' aliases and model IDs, set with Set; the effort is one
// of the valid levels, set on picking. Clearing either removes its Tag,
// so the Ticket goes back to its Project's settings.
export function ModelChoice({ project, ticket: t, reported = NO_REPORT }: ModelChoiceProps) {
  const api = useApi();
  const harness = useHarnessName(project);
  const mc = t.model_choice;
  const id = useId();
  const { busy, error, run } = useAct();
  if (!mc) return null;
  const tag = { model: t.tags.model ?? "", effort: t.tags.effort ?? "" };
  const suggestions = modelSuggestions(reported);
  const levels = effortOptions(reported.effort_levels, tag.effort);
  const setEffort = (effort: string) =>
    run(() => (effort ? api.setTags(project, t.id, { effort }) : api.removeTags(project, t.id, ["effort"])));

  return (
    // A group rather than a fieldset, which can't take part in the
    // controls' grid.
    <div role="group" className="model-choice small" aria-label="Model and effort">
      <div className="model-choice-row">
        <span>Model</span>
        {/* Keyed on the Tag, so the picker follows a change made elsewhere. */}
        <ModelPicker
          key={tag.model}
          tag={tag.model}
          list={suggestions.length ? `${id}-models` : undefined}
          busy={busy}
          set={(model) => run(() => api.setTags(project, t.id, { model }))}
          clear={() => run(() => api.removeTags(project, t.id, ["model"]))}
        />
        <ModelSuggestions id={`${id}-models`} suggestions={suggestions} />
        <span className="muted">
          Using <span data-testid="model-applies">{applied(mc.model, reported.model_flag, harness)}</span>
        </span>
      </div>
      <div className="model-choice-row">
        <span>Effort</span>
        <span className="ticket-control">
          <Select
            aria-label="Effort Tag"
            value={tag.effort}
            disabled={busy}
            onChange={setEffort}
            placeholder="Project's settings"
            options={levels.map((l) => ({ value: l }))}
          />
        </span>
        <span className="muted">
          Using <span data-testid="effort-applies">{applied(mc.effort, reported.effort_flag, harness)}</span>
        </span>
      </div>
      {error && (
        <p role="alert" className="warning">
          {error}
        </p>
      )}
    </div>
  );
}

function ModelPicker(props: { tag: string; list?: string; busy: boolean; set(model: string): void; clear(): void }) {
  const [draft, setDraft] = useState(props.tag);
  const model = draft.trim();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    props.set(model);
  };
  return (
    <form onSubmit={submit}>
      <input aria-label="Model Tag" list={props.list} value={draft} placeholder="Project's settings" onChange={(e) => setDraft(e.target.value)} />{" "}
      <Button type="submit"  aria-label="Set model" disabled={props.busy || !model || model === props.tag}>
        Set
      </Button>
      {props.tag && (
        <>
          {" "}
          <Button type="button"  aria-label="Clear model" disabled={props.busy} onClick={props.clear}>
            Clear
          </Button>
        </>
      )}
    </form>
  );
}

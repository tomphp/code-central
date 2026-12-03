// "New requirement", "New Map", "New Small Change", "New Bug", "New Prototype" and "Retro": buttons that each
// open the same popup, one free-text box. A new Requirement or Map goes to
// the filtered Project, or the only one; with several and none filtered,
// the popup asks which. A Prototype goes on the Spec whose view it is on. A
// Retro looks back on the finished work whose view it is on; its one text
// box, the Note, is optional.
// "Write the Spec", in a finished Map's header, opens the New requirement
// popup prefilled from the Map and submits it with the Map. A caller can
// render its own opening control in place of the button, such as a menu
// item; the popup goes in a portal on the body, so it outlives a menu that
// closes behind it.
import { useId, useState, type FormEvent, type KeyboardEvent, type ReactNode } from "react";
import type { Api } from "../api/api";
import { projectOf } from "../api/api";
import { useApi } from "../live";
import type { ApiError, ProjectRow, SpecAcknowledgement, TicketAcknowledgement } from "../api/types";
import { Button } from "../controls/Button";
import { PopupShell } from "../controls/PopupShell";
import { Select } from "../controls/Select";
import { clearUnsent, storedLastProject, storedUnsent, storeLastProject, storeUnsent, type NewKind } from "../inbox/newPreference";

export interface NewRequirementProps {
  // projects are the Projects a Requirement, Map or Small Change can go to:
  // the active ones.
  projects: ProjectRow[];
  // project is the filtered Project, if any.
  project?: string;
  onSubmitted(r: { spec: SpecAcknowledgement }): void;
  // trigger renders the control that opens the popup, given what opens
  // it, in place of the button.
  trigger?(open: () => void): ReactNode;
}

// Kind is what a button submits: its words, and the write it calls,
// which resolves to R.
interface Kind<R> {
  button: string;
  variant: "default" | "primary";
  // noun names the text box.
  noun: string;
  placeholder: string;
  creates: string;
  // text prefills the text box.
  text?: string;
  // straight offers the "Straight to Spec" checkbox, and says what ticking
  // it creates.
  straight?: { creates: string };
  // draftable shows Save as Draft, which calls submit with draft true.
  draftable?: boolean;
  // submitLabel is the submit button's words, in place of "Submit <noun>".
  submitLabel?: string;
  // optional lets the text be empty.
  optional?: boolean;
  // remember keeps the Unsent text under this kind, and the Last Project.
  remember?: NewKind;
  submit(api: Api, project: string, text: string, draft: boolean, straight: boolean): Promise<R>;
}

const REQUIREMENT: Kind<{ spec: SpecAcknowledgement }> = {
  button: "New requirement",
  variant: "primary",
  noun: "Requirement",
  placeholder: "Describe what you want built. The first line becomes the working title.",
  creates: "Creates a Spec and its Grilling, Spec and Tickets Stages. A Factory picks up Grilling.",
  straight: { creates: "Creates a Spec and its Spec and Tickets Stages. A Factory picks up Spec." },
  draftable: true,
  remember: "requirement",
  submit: (api, project, text, draft, straight) => api.submitRequirement(project, text, undefined, straight, draft),
};

const MAP: Kind<{ spec: SpecAcknowledgement }> = {
  button: "New Map",
  variant: "default",
  noun: "Map",
  placeholder: "Describe where you want to get to. The first line becomes the working title.",
  creates: "Creates a Map and its Charting Ticket. A Factory picks up Charting.",
  draftable: true,
  remember: "map",
  submit: (api, project, text, draft) => api.submitMap(project, text, draft),
};

const SMALL_CHANGE: Kind<TicketAcknowledgement> = {
  button: "New Small Change",
  variant: "default",
  noun: "Small Change",
  placeholder: "Describe the change you want. The first line becomes the Ticket's title.",
  creates: "Creates a Ready Ticket on the Small Changes Spec. A Factory builds it and it lands on its own.",
  draftable: true,
  remember: "small-change",
  submit: (api, project, text, draft) => api.submitSmallChange(project, text, draft),
};

const BUG: Kind<TicketAcknowledgement> = {
  button: "New Bug",
  variant: "default",
  noun: "Bug",
  placeholder: "Describe the bug: what you did, what happened, what you expected. The first line becomes the Ticket's title.",
  creates: "Creates a Ready Bug on the Bugs Spec. A Factory investigates it and suggests how to fix it.",
  draftable: true,
  remember: "bug",
  submit: (api, project, text, draft) => api.submitBug(project, text, draft),
};

// prototypeOn is New Prototype on spec.
const prototypeOn = (spec: string): Kind<TicketAcknowledgement> => ({
  button: "New Prototype",
  variant: "default",
  noun: "Prototype",
  placeholder: "Describe what to try out, and the decision it should inform. The first line becomes the title.",
  creates: "Creates a Ready Prototype on this Spec. A Factory builds it on a branch that never lands.",
  submit: (api, project, text) => api.submitPrototype(project, spec, text),
});

// ticketOn is New Ticket on spec: a Ready or Draft Ticket from the text.
const ticketOn = (spec: string): Kind<TicketAcknowledgement> => ({
  button: "New Ticket",
  variant: "default",
  noun: "Ticket",
  placeholder: "Describe the work. The first line becomes the Ticket's title.",
  creates: "Creates a Ready Ticket on this Spec. A Factory builds it.",
  draftable: true,
  submit: (api, project, text, draft) => api.newTicket(project, spec, text, draft),
});

// retroOn is Retro on target, a Done or Cancelled Ticket or a Finished Spec:
// the note is optional.
const retroOn = (target: string): Kind<TicketAcknowledgement> => ({
  button: "Retro",
  variant: "default",
  noun: "Note",
  placeholder: "Anything the Retro should look into, or leave this empty.",
  creates: "Creates a Ready Retro. A Factory reads the work's session logs and suggests what to change.",
  submitLabel: "Start retro",
  optional: true,
  submit: (api, project, text) => api.submitRetro(project, target, text.trim() || undefined),
});

export function NewRequirement(props: NewRequirementProps) {
  return <NewFromText kind={REQUIREMENT} {...props} />;
}

export function NewMap(props: NewRequirementProps) {
  return <NewFromText kind={MAP} {...props} />;
}

export interface NewSmallChangeProps extends Omit<NewRequirementProps, "onSubmitted"> {
  onSubmitted(t: TicketAcknowledgement): void;
}

export function NewSmallChange(props: NewSmallChangeProps) {
  return <NewFromText kind={SMALL_CHANGE} {...props} />;
}

export function NewBug(props: NewSmallChangeProps) {
  return <NewFromText kind={BUG} {...props} />;
}

export interface WriteTheSpecProps {
  // map is the finished Map, with its Destination.
  map: { id: string; title: string; destination: string };
  onSubmitted(r: { spec: SpecAcknowledgement }): void;
}

// WriteTheSpec makes a Requirement from a finished Map, with no grilling
// Stage: its text starts as the Map's title, a link to it and its
// Destination.
export function WriteTheSpec({ map, onSubmitted }: WriteTheSpecProps) {
  const kind: Kind<{ spec: SpecAcknowledgement }> = {
    ...REQUIREMENT,
    straight: undefined,
    draftable: false,
    remember: undefined,
    button: "Write the Spec",
    submitLabel: "Write the Spec",
    variant: "default",
    creates: "Creates a Spec and its Spec and Tickets Stages, from the Map's decisions. A Factory picks up Spec.",
    text: [map.title, `From the Map [${map.id}](${map.id}).`, map.destination].filter(Boolean).join("\n\n") + "\n",
    submit: (api, project, text) => api.submitRequirement(project, text, map.id),
  };
  return <NewFromText kind={kind} projects={[]} project={projectOf(map.id)} onSubmitted={onSubmitted} />;
}

export interface NewPrototypeProps {
  // spec is the Spec the Prototype goes on.
  spec: string;
  onSubmitted(t: TicketAcknowledgement): void;
}

export function NewPrototype({ spec, onSubmitted }: NewPrototypeProps) {
  return <NewFromText kind={prototypeOn(spec)} projects={[]} project={projectOf(spec)} onSubmitted={onSubmitted} />;
}

export interface NewTicketProps {
  // spec is the Spec the Ticket goes on.
  spec: string;
  onSubmitted(t: TicketAcknowledgement): void;
}

export function NewTicket({ spec, onSubmitted }: NewTicketProps) {
  return <NewFromText kind={ticketOn(spec)} projects={[]} project={projectOf(spec)} onSubmitted={onSubmitted} />;
}

export interface NewRetroProps {
  // target is the finished Ticket or Spec the Retro looks back on.
  target: string;
  onSubmitted(t: TicketAcknowledgement): void;
}

export function NewRetro({ target, onSubmitted }: NewRetroProps) {
  return <NewFromText kind={retroOn(target)} projects={[]} project={projectOf(target)} onSubmitted={onSubmitted} />;
}

const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform);

interface NewFromTextProps<R> {
  kind: Kind<R>;
  projects: ProjectRow[];
  project?: string;
  onSubmitted(r: R): void;
  trigger?(open: () => void): ReactNode;
}

function NewFromText<R>({ kind, projects, project, onSubmitted, trigger }: NewFromTextProps<R>) {
  const [open, setOpen] = useState(false);
  return (
    <>
      {trigger ? (
        trigger(() => setOpen(true))
      ) : (
        <Button variant={kind.variant} onClick={() => setOpen(true)}>
          {kind.button}
        </Button>
      )}
      {open && (
        <NewFromTextPopup
          kind={kind}
          projects={projects}
          project={project}
          onClose={() => setOpen(false)}
          onSubmitted={(r) => {
            setOpen(false);
            onSubmitted(r);
          }}
        />
      )}
    </>
  );
}

// NewFromTextPopup is the one free-text box's popup, with its actions.
function NewFromTextPopup<R>({ kind, projects, project, onClose, onSubmitted }: NewFromTextProps<R> & { onClose(): void }) {
  const api = useApi();
  const [text, setText] = useState(() => (kind.remember ? storedUnsent(kind.remember) : kind.text ?? ""));
  const ask = !project && projects.length > 1;
  const [lastProject] = useState(() => (kind.remember ? storedLastProject() : undefined));
  const lastOffered = projects.find((p) => p.key === lastProject)?.key;
  // Until the human picks one, the Project follows the props, so a popup
  // opened before the Projects are read still has one once they are.
  const [picked, setPicked] = useState<string>();
  const chosen = picked ?? project ?? lastOffered ?? projects[0]?.key ?? "";
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [straight, setStraight] = useState(false);
  const formId = useId();

  const recordProject = () => {
    if (kind.remember && ask && chosen) storeLastProject(chosen);
  };
  const close = () => {
    recordProject();
    onClose();
  };
  const edit = (next: string) => {
    setText(next);
    if (kind.remember) storeUnsent(kind.remember, next);
  };
  const send = (draft: boolean) => {
    if ((!text.trim() && !kind.optional) || !chosen) return;
    setBusy(true);
    setError(undefined);
    kind.submit(api, chosen, text, draft, straight).then(
      (r) => {
        if (kind.remember) clearUnsent(kind.remember);
        recordProject();
        onSubmitted(r);
      },
      (e: ApiError) => {
        setBusy(false);
        setError(e.message);
      },
    );
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    send(false);
  };
  const canSubmit = !busy && (!!text.trim() || !!kind.optional) && !!chosen;
  const canDraft = !!kind.draftable && !busy && !!text.trim() && !!chosen;
  // chord is the popup's own keys: Mod↵ submits and Mod⇧↵ saves a draft, from anywhere in it.
  const chord = (e: KeyboardEvent) => {
    if (e.key !== "Enter" || !(e.metaKey || e.ctrlKey)) return;
    const allowed = e.shiftKey ? canDraft : canSubmit;
    e.preventDefault();
    if (allowed) send(e.shiftKey);
  };
  const mod = isMac() ? "⌘" : "Ctrl";

  return (
    <PopupShell
      title={kind.button}
      onClose={close}
      onKeyDown={chord}
      actions={
        <>
          <span className="muted small">{kind.straight && straight ? kind.straight.creates : kind.creates}</span>
          <Button type="button" onClick={close}>
            Cancel
          </Button>
          {kind.draftable && (
            <Button type="button" title={`${mod}⇧↵`} disabled={!canDraft} onClick={() => send(true)}>
              Save as Draft
            </Button>
          )}
          <Button type="submit" form={formId} variant="primary" title={`${mod}↵`} disabled={!canSubmit}>
            {kind.submitLabel ?? `Submit ${kind.noun.toLowerCase()}`}
          </Button>
        </>
      }
    >
      <form id={formId} onSubmit={submit}>
        {ask && (
          <label className="modal-project small">
            Project{" "}
            <Select
              value={chosen}
              onChange={setPicked}
              options={projects.map((p) => ({ value: p.key, label: p.display_name }))}
            />
          </label>
        )}
        <textarea
          aria-label={kind.noun}
          placeholder={kind.placeholder}
          rows={8}
          value={text}
          autoFocus
          onChange={(e) => edit(e.target.value)}
        />
        {kind.straight && (
          <label className="modal-straight small">
            <input type="checkbox" checked={straight} onChange={(e) => setStraight(e.target.checked)} /> Straight to Spec (no grilling)
          </label>
        )}
        {error && <p className="warning">{error}</p>}
      </form>
    </PopupShell>
  );
}

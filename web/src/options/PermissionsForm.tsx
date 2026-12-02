import { useEffect, useId, useState, type FormEvent } from "react";
import { useApi } from "../live";
import type { ApiError, ProjectRow } from "../api/types";
import { Button } from "../controls/Button";
import { Field } from "../controls/Field";
import { Refusal } from "./Refusal";

const LISTS = ["allow", "deny"] as const;
type List = (typeof LISTS)[number];

const toText = (rules: string[]) => rules.join("\n");
const toRules = (text: string) =>
  text
    .split("\n")
    .map((l) => l.trim())
    .filter((l) => l !== "");

// PermissionsForm is the Project's Permissions setting (Spec
// code-central-1357): an allow and a deny list, one rule per line. It never
// parses a rule; a refusal is the service's, shown against the list it names.
export function PermissionsForm({ project }: { project: ProjectRow }) {
  const api = useApi();
  const stored = project.permissions;
  const storedAllow = toText(stored.allow);
  const storedDeny = toText(stored.deny);
  const [draft, setDraft] = useState({ allow: storedAllow, deny: storedDeny });
  const [error, setError] = useState<ApiError>();
  const id = useId();
  useEffect(() => setDraft({ allow: storedAllow, deny: storedDeny }), [storedAllow, storedDeny]);

  const changed = LISTS.some((l) => draft[l] !== toText(stored[l]));
  const refusalFor = (list: List) => (error?.field === list ? error : undefined);
  const unplaced = error && !LISTS.some(refusalFor) ? error : undefined;
  const write = (change: Parameters<typeof api.setPermissions>[1]) => {
    setError(undefined);
    api.setPermissions(project.key, change).then(undefined, (e: ApiError) => setError(e));
  };
  const save = (e: FormEvent) => {
    e.preventDefault();
    write({ allow: toRules(draft.allow), deny: toRules(draft.deny) });
  };

  return (
    <form onSubmit={save} noValidate>
      <p className="project-options-hint">
        The Permission Rules each Turn of the Project's Factories runs under, one per line. Check Commands and Code
        Central's own tools are always allowed.
      </p>
      {stored.defaults && <p className="muted">Using the defaults</p>}
      {LISTS.map((list) => {
        const refusal = refusalFor(list);
        return (
          <div key={list}>
            <Field label={list === "allow" ? "Allow" : "Deny"}>
              <textarea
                rows={5}
                value={draft[list]}
                aria-describedby={refusal ? `${id}-${list}-error` : undefined}
                onChange={(e) => {
                  setDraft({ ...draft, [list]: e.target.value });
                  setError(undefined);
                }}
              />
            </Field>
            {refusal && <Refusal id={`${id}-${list}-error`} error={refusal} />}
          </div>
        );
      })}
      {unplaced && <Refusal id={`${id}-error`} error={unplaced} />}
      <div className="project-options-actions">
        <Button type="submit" variant="primary" disabled={!changed}>
          Save permissions
        </Button>
        {!stored.defaults && (
          <Button type="button" onClick={() => write({ useDefaults: true })}>
            Use the defaults
          </Button>
        )}
      </div>
    </form>
  );
}

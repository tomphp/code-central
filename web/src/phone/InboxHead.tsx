// The Inbox's phone-only parts: its head, in place of the rail, with + New
// and the Projects and lists as strips that scroll sideways, and the Back bar
// that leaves an open Ticket or Spec for the list.
import type { ReactNode } from "react";
import { Back } from "../controls/Icon";

export interface InboxHeadProps {
  newButton: ReactNode;
  projects: ReactNode;
  lists: ReactNode;
}

export function InboxHead({ newButton, projects, lists }: InboxHeadProps) {
  return (
    <header className="phone-head">
      <div className="phone-head-row">
        <h1>Code Central</h1>
        {newButton}
      </div>
      <div className="phone-strip" role="group" aria-label="Projects">
        {projects}
      </div>
      <div className="phone-strip" role="group" aria-label="Lists">
        {lists}
      </div>
    </header>
  );
}

export function BackBar({ onBack }: { onBack(): void }) {
  return (
    <div className="phone-back">
      <button type="button" onClick={onBack}>
        <Back size={18} /> Back
      </button>
    </div>
  );
}

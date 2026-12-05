// The phone's view heads: the Phone head at the top of every full-page view,
// sticky in the rail's colours, and the Inbox's Back bar that takes its place
// while a Ticket or Spec is open.
import type { ReactNode } from "react";
import { Back } from "../controls/Icon";

export interface PhoneHeadProps {
  title: string;
  // titleExtra sits beside the title, as Focus Mode's count does.
  titleExtra?: ReactNode;
  // action sits at the right of the title row, as + New ▾ does.
  action?: ReactNode;
  // picker is the Project picker button, on a view with a Project scope.
  picker?: ReactNode;
  // controls are the Controls row's contents, a group the view names.
  controls?: { label: string; content: ReactNode };
}

export function PhoneHead({ title, titleExtra, action, picker, controls }: PhoneHeadProps) {
  return (
    <header className="phone-head">
      <div className="phone-head-row">
        <h1>{title}</h1>
        {titleExtra}
        {action && <div className="phone-head-action">{action}</div>}
      </div>
      {picker}
      {controls && (
        <div className="phone-strip" role="group" aria-label={controls.label}>
          {controls.content}
        </div>
      )}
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

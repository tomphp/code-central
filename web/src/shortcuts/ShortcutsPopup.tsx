// The Keyboard shortcuts popup that `?` opens: every row of the table the
// host's sequence reader reads, then the popups' own chords.
import { PopupShell } from "../controls/PopupShell";
import { modKey } from "./platform";
import { POPUP_CHORDS, SHORTCUTS, type Shortcut } from "./table";

const GROUPS: readonly Shortcut["group"][] = ["Go to", "New", "Other"];

export function ShortcutsPopup({ onClose }: { onClose(): void }) {
  const mod = modKey();
  return (
    <PopupShell title="Keyboard shortcuts" size="narrow" onClose={onClose}>
      {GROUPS.map((group) => (
        <Section key={group} heading={group} rows={SHORTCUTS.filter((s) => s.group === group).map((s) => [s.keys.join(" "), s.does])} />
      ))}
      <Section heading="In a free-text popup" rows={POPUP_CHORDS.map((c) => [`${mod}${c.chord}`, c.does])} />
    </PopupShell>
  );
}

function Section({ heading, rows }: { heading: string; rows: string[][] }) {
  return (
    <section className="shortcuts-group" aria-label={heading}>
      <div className="popover-heading">{heading}</div>
      <dl>
        {rows.map(([keys, does]) => (
          <div key={keys} className="shortcuts-row">
            <dt>
              <kbd>{keys}</kbd>
            </dt>
            <dd>{does}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

import { ToggleGroup } from "../controls/ToggleGroup";

// ListToggleBar is the bar above a Ticket list: the grouping, and on the
// All Tickets list Show finished too.
export function ListToggleBar(p: {
  tickets: boolean;
  grouping: "spec" | "ticket";
  onGroup(g: "spec" | "ticket"): void;
  showFinished: boolean;
  onShowFinished(on: boolean): void;
}) {
  return (
    <div className="bs-toggle-bar">
      <ToggleGroup
        label="Group the list"
        options={[
          { value: "ticket", label: "Ticket" },
          { value: "spec", label: "Spec" },
        ]}
        value={p.grouping}
        onChange={p.onGroup}
      />
      {p.tickets && (
        <div className="bs-toggle">
          <button
            aria-pressed={p.showFinished}
            onClick={() => p.onShowFinished(!p.showFinished)}
          >
            Show finished
          </button>
        </div>
      )}
    </div>
  );
}

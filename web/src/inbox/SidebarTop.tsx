// The top row of the inbox sidebar: the split "+ New ▾", primary and full
// width, and Focus with its station. The row places the ▾'s menu across its width.
import { NewSplit, type NewSplitProps } from "../requirement/NewSplit";
import { Button } from "../controls/Button";
import { Station } from "../controls/Icon";
import { keysOf } from "../shortcuts/table";

export interface SidebarTopProps {
  // newProps are what + New ▾ needs, all but its variant, which is primary.
  newProps: Omit<NewSplitProps, "variant">;
  onFocusMode(): void;
}

// SidebarTop is the sidebar's top row: + New ▾ and Focus.
export function SidebarTop({ newProps, onFocusMode }: SidebarTopProps) {
  return (
    <div className="new-row">
      <NewSplit variant="primary" {...newProps} />
      <Button onClick={onFocusMode} aria-keyshortcuts={keysOf("go-focus")}>
        <Station /> Focus <kbd aria-hidden="true">{keysOf("go-focus")}</kbd>
      </Button>
    </div>
  );
}

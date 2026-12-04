// The one-line header of a full-width view: its title, a left slot, a
// spacer, the search box, then a right slot. Focus Mode's is "Focus". On
// the phone Search is in the Tab bar's More sheet instead.
import type { ReactNode } from "react";
import { usePhoneLayout } from "../phone/phoneLayout";
import { SearchBox } from "../search/opener";

export interface ViewHeaderProps {
  title?: string;
  left?: ReactNode;
  right?: ReactNode;
}

export function ViewHeader({ title, left, right }: ViewHeaderProps) {
  const onPhone = usePhoneLayout();
  return (
    <header className="view-head">
      {title && <h1>{title}</h1>}
      {left}
      <div className="view-head-spacer" />
      {!onPhone && <SearchBox />}
      {right}
    </header>
  );
}

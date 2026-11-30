// move: the human moves a Ticket to any State but its own, Needs Answer
// and Failed (entered only by a Round or a Failure Report). This file is
// the pattern for every human action: declare its body and result by
// merging into TicketActions.
import type { State, TicketAcknowledgement } from "../types";

declare module "../api" {
  interface TicketActions {
    move: { body: { to_state: State }; result: TicketAcknowledgement };
  }
}

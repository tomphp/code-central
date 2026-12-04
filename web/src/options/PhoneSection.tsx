// The Phone section of Options (Spec code-central-1446): using Code
// Central from a phone. Each part is its own block under one heading.
import type { PushWindow } from "../phone/push";
import { PushNotifications } from "./PushNotifications";

export interface PhoneSectionProps {
  pushWindow: PushWindow;
  now: () => Date;
}

export function PhoneSection({ pushWindow, now }: PhoneSectionProps) {
  return (
    <section className="option phone" aria-labelledby="option-phone">
      <h2 id="option-phone">Phone</h2>
      <PushNotifications pushWindow={pushWindow} now={now} />
    </section>
  );
}

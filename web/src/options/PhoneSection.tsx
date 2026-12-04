// The Phone section of Options (Spec code-central-1446): using Code
// Central from a phone. Each part is its own block under one heading.
import type { PushWindow } from "../phone/push";
import { PushNotifications } from "./PushNotifications";
import { Tailnet } from "./Tailnet";

// PhoneSectionProps carry the browser that gets Push Notifications and the clock.
export interface PhoneSectionProps {
  pushWindow: PushWindow;
  now: () => Date;
}

// PhoneSection is the Phone section, after the other Options.
export function PhoneSection({ pushWindow, now }: PhoneSectionProps) {
  return (
    <section className="option phone" aria-labelledby="option-phone">
      <h2 id="option-phone">Phone</h2>
      <Tailnet />
      <PushNotifications pushWindow={pushWindow} now={now} />
    </section>
  );
}

// The Phone section of Options (Spec code-central-1446): using Code
// Central from a phone. Each part is its own block under one heading.
import { usePhoneLayout } from "../phone/phoneLayout";
import type { PushWindow } from "../phone/push";
import { PushNotifications } from "./PushNotifications";
import { Tailnet } from "./Tailnet";

// PhoneSectionProps carry the browser that gets Push Notifications and the clock.
export interface PhoneSectionProps {
  pushWindow: PushWindow;
  now: () => Date;
}

// PhoneSection is the Phone section, after the other Options; on the phone
// it comes first, with Push notifications at its top.
export function PhoneSection({ pushWindow, now }: PhoneSectionProps) {
  const onPhone = usePhoneLayout();
  const push = <PushNotifications pushWindow={pushWindow} now={now} />;
  return (
    <section className="option phone" aria-labelledby="option-phone">
      <h2 id="option-phone">Phone</h2>
      {onPhone && push}
      <Tailnet />
      {!onPhone && push}
    </section>
  );
}

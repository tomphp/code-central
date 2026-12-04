// The Push notifications block: whether a device gets Push Notifications,
// and one button that turns them on for this device or off. A browser
// that can't push is told what it needs in place of the button.
import { useEffect, useMemo, useState } from "react";
import type { PhoneView } from "../api/types";
import { Button } from "../controls/Button";
import { ago } from "../format";
import { useApi, usePhone } from "../live";
import { pushOf, type PushWindow } from "../phone/push";

// PushNotificationsProps carry the browser that gets Push Notifications and the clock.
export interface PushNotificationsProps {
  pushWindow: PushWindow;
  now: () => Date;
}

// PushNotifications is the Push notifications block.
export function PushNotifications({ pushWindow, now }: PushNotificationsProps) {
  const api = useApi();
  const phone = usePhone();
  const push = useMemo(() => pushOf(pushWindow), [pushWindow]);
  // mine is this browser's Push Subscription's endpoint, none without one.
  const [mine, setMine] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => {
    let current = true;
    push.endpoint().then((e) => current && setMine(e));
    return () => {
      current = false;
    };
  }, [push, phone.data]);

  const view = phone.data;
  const onHere = !!view?.push.on && view.push.endpoint === mine;

  const attempt = (work: () => Promise<unknown>) => {
    setBusy(true);
    work().then(
      () => setError(undefined),
      (e: Error) => setError(e.message),
    ).finally(() => setBusy(false));
  };
  const turnOn = () =>
    attempt(async () => {
      const subscription = await push.subscribe(view!.vapid_public_key);
      setMine(subscription.endpoint);
      await api.setPushSubscription({ subscription, device: push.device });
    });
  const turnOff = () =>
    attempt(async () => {
      await push.unsubscribe();
      setMine(undefined);
      await api.clearPushSubscription();
    });

  const shownError = error ?? (!view ? phone.error?.message : undefined);
  return (
    <section className="phone-block" aria-labelledby="phone-push">
      <h3 id="phone-push">Push notifications</h3>
      {view && (
        <p role="status" className="option-hint">
          {stateOf(view, onHere, now())}
        </p>
      )}
      {view?.last_failure && (
        <p className="option-hint warning">
          The last Push Notification failed {ago(now(), view.last_failure.when)}: {failureOf(view.last_failure)}
        </p>
      )}
      {push.need ? (
        <p className="option-hint">{push.need}</p>
      ) : (
        <Button
          variant="primary"
          className="phone-push-button"
          disabled={!view || busy}
          onClick={onHere ? turnOff : turnOn}
        >
          {onHere ? "Turn off" : "Turn on for this device"}
        </Button>
      )}
      {shownError && (
        <p role="alert" className="warning">
          {shownError}
        </p>
      )}
    </section>
  );
}

function stateOf({ push }: PhoneView, onHere: boolean, now: Date): string {
  if (!push.on) return "Off: no device gets Push Notifications.";
  const since = `turned on ${ago(now, push.made!)}.`;
  return onHere ? `On for this device, ${since}` : `On for another device, ${push.device}, ${since}`;
}

function failureOf({ status, error }: NonNullable<PhoneView["last_failure"]>): string {
  return status ? `${status} ${error}` : error;
}

// The Tailnet block: whether the phone can reach the service, in the words
// `serve` prints, and when it can, the URL and its QR code. On the phone,
// already the device that would scan it, there's no QR code.
import type { TailnetView } from "../api/types";
import { usePhone } from "../live";
import { usePhoneLayout } from "../phone/phoneLayout";
import { QRCode } from "../phone/QRCode";

// Tailnet is the Tailnet block.
export function Tailnet() {
  const tailnet = usePhone().data?.tailnet;
  const onPhone = usePhoneLayout();
  return (
    <section className="phone-block" aria-labelledby="phone-tailnet">
      <h3 id="phone-tailnet">Tailnet</h3>
      {tailnet && (
        <p role="status" className="option-hint">
          {statusLine(tailnet)}
        </p>
      )}
      {tailnet?.on && tailnet.url && (
        <>
          <a href={tailnet.url}>{tailnet.url}</a>
          {!onPhone && <QRCode text={tailnet.url} className="phone-qr" />}
        </>
      )}
    </section>
  );
}

function statusLine({ on, url, login, reason }: TailnetView): string {
  if (on) return `Tailnet: ${url} for ${login}`;
  return reason ? `Tailnet: off (${reason})` : "Tailnet: off";
}

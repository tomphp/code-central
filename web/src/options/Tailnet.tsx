// The Tailnet block: whether the phone can reach the service, in the words
// `serve` prints, and when it can, the URL and its QR code.
import type { TailnetView } from "../api/types";
import { usePhone } from "../live";
import { QRCode } from "../phone/QRCode";

// Tailnet is the Tailnet block.
export function Tailnet() {
  const tailnet = usePhone().data?.tailnet;
  return (
    <section className="phone-block" aria-labelledby="phone-tailnet">
      <h3 id="phone-tailnet">Tailnet</h3>
      {tailnet && (
        <p role="status" className="option-hint">
          {lineOf(tailnet)}
        </p>
      )}
      {tailnet?.on && tailnet.url && (
        <>
          <a href={tailnet.url}>{tailnet.url}</a>
          <QRCode text={tailnet.url} className="phone-qr" />
        </>
      )}
    </section>
  );
}

function lineOf({ on, address, login, reason }: TailnetView): string {
  if (on) return `Tailnet: https://${address} for ${login}`;
  return reason ? `Tailnet: off (${reason})` : "Tailnet: off";
}

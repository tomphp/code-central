// A QR code of text, drawn as one SVG path in the browser: no image is
// fetched. Dark on white with its quiet zone, whatever the theme, so a
// phone's camera reads it.
import { useMemo } from "react";
import { qrModules } from "./qr";

const QUIET_ZONE = 4;

// QRCodeProps carry the text the code holds and the className to style it by.
export interface QRCodeProps {
  text: string;
  className?: string;
}

// QRCode draws text, or nothing when it is too long for the encoder.
export function QRCode({ text, className }: QRCodeProps) {
  const modules = useMemo(() => {
    try {
      return qrModules(text);
    } catch (e) {
      if (e instanceof RangeError) return undefined;
      throw e;
    }
  }, [text]);
  if (!modules) return null;

  const size = modules.length + 2 * QUIET_ZONE;
  const path = modules
    .flatMap((row, y) => row.map((dark, x) => (dark ? `M${x + QUIET_ZONE} ${y + QUIET_ZONE}h1v1h-1z` : "")))
    .join("");
  return (
    <svg role="img" aria-label={`QR code for ${text}`} className={className} viewBox={`0 0 ${size} ${size}`} shapeRendering="crispEdges">
      <rect width={size} height={size} fill="#fff" />
      <path d={path} fill="#000" />
    </svg>
  );
}

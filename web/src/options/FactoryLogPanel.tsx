import { useEffect, useLayoutEffect, useRef, useState } from "react";
import type { FactoryLogLine } from "../api/types";
import { useApi } from "../live";

// AT_BOTTOM is how close to the bottom, in pixels, still counts as at it.
const AT_BOTTOM = 8;

// FactoryLogPanel follows the Project's Factory Log line by line while it is
// mounted, from the lines held on opening. It follows the newest line while
// scrolled to the bottom. When another service runs the Managed Factory its
// Log is there, and the panel says where.
export function FactoryLogPanel({ project }: { project: string }) {
  const api = useApi();
  const [lines, setLines] = useState<FactoryLogLine[]>([]);
  const [host, setHost] = useState("");
  const box = useRef<HTMLDivElement>(null);
  const following = useRef(true);

  useEffect(() => {
    setLines([]);
    setHost("");
    return api.subscribeFactoryLog(project, {
      onLine: (l) => setLines((ls) => (ls.length && ls[ls.length - 1].seq >= l.seq ? ls : [...ls, l])),
      onHost: setHost,
    });
  }, [api, project]);

  useLayoutEffect(() => {
    const el = box.current;
    if (el && following.current) el.scrollTop = el.scrollHeight;
  }, [lines]);

  const onScroll = () => {
    const el = box.current!;
    following.current = el.scrollHeight - el.scrollTop - el.clientHeight <= AT_BOTTOM;
  };

  return (
    <div role="log" aria-label="Factory Log" className="factory-log" ref={box} onScroll={onScroll}>
      {host && <p className="muted small transcript-note">This Log is on {host}.</p>}
      {lines.map((l) => (
        <div key={l.seq} className="factory-log-line">
          {l.line}
        </div>
      ))}
    </div>
  );
}

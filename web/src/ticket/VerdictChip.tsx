const verdicts: Record<string, { text: string; tone: "danger" | "neutral" }> = {
  confirmed: { text: "Confirmed", tone: "danger" },
  "not-reproduced": { text: "Not reproduced", tone: "neutral" },
  "not-a-bug": { text: "Not a bug", tone: "neutral" },
};

// VerdictChip is a Bug's Verdict, from its verdict Tag; a missing or unknown
// value shows nothing.
export function VerdictChip({ verdict }: { verdict?: string }) {
  const v = verdict ? verdicts[verdict] : undefined;
  return v && <span className={`label verdict-chip verdict-${v.tone}`}>{v.text}</span>;
}

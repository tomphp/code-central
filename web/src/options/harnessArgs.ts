// The Harness Args as one line, quoted as the Factory prints them
// (harness.JoinArgs): an argument that holds a space or tab is in double
// quotes, with a backslash before a quote or backslash in it. It also quotes
// an empty argument and one holding a quote, which the line would read back
// as something else.

const NEEDS_QUOTES = /^$|[\s"'\\]/;

export function joinHarnessArgs(args: string[]): string {
  return args.map((a) => (NEEDS_QUOTES.test(a) ? `"${a.replace(/["\\]/g, "\\$&")}"` : a)).join(" ");
}

// splitHarnessArgs reads a line as a shell would: words split on whitespace,
// double quotes group with backslash escapes, single quotes group literally.
export function splitHarnessArgs(line: string): string[] {
  const args: string[] = [];
  let word: string | undefined;
  for (let i = 0; i < line.length; i++) {
    const c = line[i];
    if (/\s/.test(c)) {
      if (word !== undefined) args.push(word);
      word = undefined;
    } else if (c === '"' || c === "'") {
      const end = closingQuote(line, i);
      word = (word ?? "") + (c === '"' ? unescape(line.slice(i + 1, end)) : line.slice(i + 1, end));
      i = end;
    } else {
      word = (word ?? "") + c;
    }
  }
  if (word !== undefined) args.push(word);
  return args;
}

function closingQuote(line: string, open: number): number {
  const quote = line[open];
  for (let i = open + 1; i < line.length; i++) {
    if (quote === '"' && line[i] === "\\") i++;
    else if (line[i] === quote) return i;
  }
  throw new Error(`unclosed ${quote === '"' ? "double" : "single"} quote`);
}

const unescape = (s: string) => s.replace(/\\(.)/g, "$1");

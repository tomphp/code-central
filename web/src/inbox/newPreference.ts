// What the New popups remember, kept per browser: the Last Project and each
// kind's Unsent text. Where localStorage is unavailable they last in memory
// for the life of the page.
export type NewKind = "requirement" | "map" | "small-change" | "bug";

const LAST_PROJECT_KEY = "code-central.new.project";
const textKey = (kind: NewKind) => `code-central.new.text.${kind}`;

const memory = new Map<string, string>();

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return memory.get(key) ?? null;
  }
}

function write(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    if (value === null) memory.delete(key);
    else memory.set(key, value);
  }
}

export function storedLastProject(): string | undefined {
  return read(LAST_PROJECT_KEY) || undefined;
}

export function storeLastProject(project: string): void {
  write(LAST_PROJECT_KEY, project);
}

export function storedUnsent(kind: NewKind): string {
  return read(textKey(kind)) ?? "";
}

export function storeUnsent(kind: NewKind, text: string): void {
  write(textKey(kind), text);
}

export function clearUnsent(kind: NewKind): void {
  write(textKey(kind), null);
}

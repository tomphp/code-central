export const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform);

// modKey is the key the popups' chords hold: ⌘ on a Mac, Ctrl elsewhere.
export const modKey = () => (isMac() ? "⌘" : "Ctrl");

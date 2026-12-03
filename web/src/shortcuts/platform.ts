// modKey is the key the popups' chords hold: ⌘ on a Mac, Ctrl elsewhere.
const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform);

export const modKey = () => (isMac() ? "⌘" : "Ctrl");

# Keyboard shortcuts are two-key sequences with no modifier, and are ignored while typing or while a popup is open

The UI is driven by the mouse except for Search, which `/` opens when no text field has focus and ⌘K opens anywhere. The human wants keys to go to each view, open each New popup, pick the Project and list the keys. Each needs a key that the browser and the operating system leave alone.

## Decision

A **Keyboard shortcut** is one key or a two-key sequence with no modifier: a go-to is `g` and a key (`g i`, `g r`, `g t`, `g b`, `g a`, `g f`), a New is `n` and a key, and `p` and `?` are single keys. The second key must follow the first within 1.5 seconds. An unknown second key or Escape cancels the sequence. One document listener at the App's root reads them, and one predicate decides whether a key may act. A key may not act when a popup is open (the Focus popup included), when a text field has focus, when it comes from an open menu or listbox, when ⌘, Ctrl or Alt is held, or when it is a repeat. `/` for Search follows the same predicate.

The popups' ⌘↵ and ⌘⇧↵ are a deliberate exception. They belong to the open popup, act only inside it and are not Keyboard shortcuts in this sense. ⌘K stays Search's chord.

## Considered Options

- **⌘ or Ctrl chords, such as ⌘N for New.** Rejected: the browser reserves the obvious ones (⌘N, ⌘T, ⌘W, ⌘1–9, ⌘B, ⌘F) and does not let a page take them reliably.
- **Alt or Option chords.** Rejected: on macOS, Option with a letter types an accented character or a symbol, so the key the page sees depends on the keyboard layout.
- **Single keys for everything.** Rejected: there are too few memorable letters for every view and every New, and a stray key would act. A two-key sequence groups them (`g` to go, `n` for New) and the timeout limits a stray `g`.

`/` for Search is the precedent: a bare key, ignored while typing, that Gmail, GitHub and Linear users already expect.

## Consequences

Keys typed into a field, a menu or a popup are never taken from it, so no control needs to opt out. A popup's own keys are free to use ⌘ chords, because no Keyboard shortcut uses a modifier. The Keyboard shortcuts popup lists them from the same table the listener reads, so the list and the keys cannot drift apart.

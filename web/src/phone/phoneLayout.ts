// The phone layout's one breakpoint (Spec code-central-1446): below it the
// same views restyle for the phone and the Tab bar takes over navigation.
import { useSyncExternalStore } from "react";

// PHONE_QUERY is the breakpoint's media query; phone.css's @media repeats it.
export const PHONE_QUERY = "(max-width: 640px)";

const query = () => globalThis.matchMedia?.(PHONE_QUERY);

function subscribe(onChange: () => void) {
  const q = query();
  q?.addEventListener("change", onChange);
  return () => q?.removeEventListener("change", onChange);
}

// usePhoneLayout says whether the screen is below the breakpoint, following
// it as the screen turns or the window resizes.
export function usePhoneLayout(): boolean {
  return useSyncExternalStore(subscribe, () => query()?.matches ?? false);
}

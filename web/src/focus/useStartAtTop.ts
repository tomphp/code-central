// useStartAtTop scrolls what holds a Focus Item back to its top when the
// item mounts, so the next Focus Item, a Round's next Question among them,
// shows from its top rather than where the human scrolled the last one to:
// a Focus popup's card, or the page in Focus Mode.
import { useLayoutEffect, type RefObject } from "react";

export function useStartAtTop(ref: RefObject<HTMLElement | null>) {
  useLayoutEffect(() => {
    if (ref.current) scrollerOf(ref.current).scrollTop = 0;
  }, [ref]);
}

function scrollerOf(el: HTMLElement): Element {
  for (let p = el.parentElement; p; p = p.parentElement) {
    if (p.scrollHeight > p.clientHeight && /auto|scroll/.test(getComputedStyle(p).overflowY)) return p;
  }
  return document.scrollingElement ?? document.documentElement;
}

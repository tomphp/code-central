// atPhoneWidth makes the screen phone-sized for the rest of the test: a
// stand-in matchMedia, which jsdom lacks, that matches the phone
// breakpoint. The test setup unstubs it after each test.
import { vi } from "vitest";
import { PHONE_QUERY } from "./phoneLayout";

export function atPhoneWidth() {
  vi.stubGlobal("matchMedia", (media: string) => ({
    media,
    matches: media === PHONE_QUERY,
    addEventListener() {},
    removeEventListener() {},
  }));
}

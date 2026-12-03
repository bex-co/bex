import { afterEach, beforeEach, vi } from "vitest";
import { forgetGravatars } from "@/features/avatars/lib/avatar-utils";

/**
 * Gravatar for a site's avatar tests (w1/m756): jsdom loads no images, so the
 * probe UserAvatar makes for an email answers as the test says, found or not,
 * and every probe's URL is kept, so a test can tell that an email nobody may
 * see was never sent. Call it at a describe's top level; each test starts with
 * no Gravatar found and no probe made.
 */
export function stubGravatar(): {
  probes: string[];
  answer: (found: boolean) => void;
} {
  const probes: string[] = [];
  let found = false;
  class ProbeImage {
    onload: (() => void) | null = null;
    onerror: (() => void) | null = null;
    set src(value: string) {
      probes.push(value);
      const ok = found;
      queueMicrotask(() => (ok ? this.onload?.() : this.onerror?.()));
    }
  }
  beforeEach(() => {
    probes.length = 0;
    found = false;
    forgetGravatars();
    vi.stubGlobal("Image", ProbeImage);
  });
  afterEach(() => vi.unstubAllGlobals());
  return {
    probes,
    answer: (value) => {
      found = value;
    },
  };
}

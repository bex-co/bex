import { watch } from "node:fs";
import type { Plugin } from "vite";

// The inotify limit each `watch()` refusal on Linux means. Node's own messages
// ("too many open files", "no space left on device") name neither, and send the
// reader to `ulimit` or the disk.
const LIMITS: Record<string, string> = {
  EMFILE: "fs.inotify.max_user_instances",
  ENOSPC: "fs.inotify.max_user_watches",
};

/** What to say when `watch()` fails with `code`, if a host limit is why. */
function watchLimitMessage(code: string | undefined) {
  const limit = code && LIMITS[code];
  if (!limit) return undefined;
  return [
    `this host has used up ${limit}, which every process of your user shares, so the dev server cannot watch files.`,
    "Stop dev servers you no longer need, or raise the limit (needs root; lasts until a reboot unless it is also in /etc/sysctl.d/):",
    "  sudo sysctl -w fs.inotify.max_user_instances=1024 fs.inotify.max_user_watches=1048576",
  ].join("\n");
}

/** Refuses to start `vite dev` on a Linux host that cannot watch files. */
export function watchLimit(watchPath: typeof watch = watch): Plugin {
  return {
    name: "bex:watch-limit",
    apply: "serve",
    config(_, { isPreview, mode }) {
      if (process.platform !== "linux" || isPreview || mode === "test") return;
      try {
        watchPath(process.cwd()).close();
      } catch (err) {
        const message = watchLimitMessage((err as NodeJS.ErrnoException).code);
        throw message ? new Error(message, { cause: err }) : err;
      }
    },
  };
}

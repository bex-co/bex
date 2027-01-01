import { useRouter } from "@tanstack/react-router";
import { RELOAD_WAITS } from "@/common/lib/preload-error-reload";
import source from "./entry-reload-script.js.txt?raw";

/** The script, with the waits it shares with the chunks' reloads filled in. */
// eslint-disable-next-line react-refresh/only-export-components -- as theme-script.tsx
export const entryReloadScript = source.replace(
  "__RELOAD_WAITS__",
  JSON.stringify(RELOAD_WAITS),
);

/**
 * Reload when the page's entry script will not load. During a rollout one pod
 * renders the document and the other, which lacks that build's files, answers
 * its script with a 404: the page paints and never responds. The app's own
 * recovery (preload-error-reload.ts) is in the script that is missing. A script
 * element's error event does not bubble, so this listens while it is captured;
 * a chunk the entry imports fails the entry's element too. The reload can meet
 * the other pod again, so an address reloads a tab once for each of
 * `RELOAD_WAITS`, and then never again: two builds answering in turn cannot
 * loop.
 */
export function EntryReloadScript() {
  const nonce = useRouter().options.ssr?.nonce;
  return (
    <script
      nonce={nonce}
      dangerouslySetInnerHTML={{ __html: entryReloadScript }}
    />
  );
}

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
 * Repair a page that a rollout's other pod left without its entry script or a
 * stylesheet. One pod renders the document and the other, which lacks that
 * build's files, answers for them with a 404. An element's error event does not
 * bubble, so this listens while it is captured.
 *
 * Without its entry script the page paints and never responds, and the app's own
 * recovery (preload-error-reload.ts) is in the script that is missing; a chunk
 * the entry imports fails the entry's element too. So it reloads. The reload can
 * meet the other pod again, so an address reloads a tab once for each of
 * `RELOAD_WAITS`, and then never again: two builds answering in turn cannot
 * loop.
 *
 * Without a stylesheet the page responds, and a reload would lose what was typed
 * on it. So the sheet is asked for again where it stands, after the same waits.
 * That cannot help once the last pod of the document's build is gone: from the
 * third time on a page nobody has typed or clicked on reloads instead, within
 * the same bound, unless its entry script failed too and sees to that. It does so
 * only for the app's own sheet, the first of the head (routes/__root.tsx):
 * without Ory's or the terminal's, the page can be used.
 *
 * React writes the head's stylesheets before this script, and a browser runs a
 * script only once the sheets before it have loaded or failed. Their error
 * events are over by then, so it looks at each sheet when it starts. The page
 * has not been painted yet, and `blocking="render"` keeps it so until the second
 * answer.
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

import { useRouter } from "@tanstack/react-router";
import source from "./entry-reload-script.js.txt?raw";

/** The script's text, for its test. */
// eslint-disable-next-line react-refresh/only-export-components -- as theme-script.tsx
export const entryReloadScript = source;

/**
 * Reload when the page's entry script will not load. During a rollout one pod
 * renders the document and the other, which lacks that build's files, answers
 * its script with a 404: the page paints and never responds. The app's own
 * recovery (preload-error-reload.ts) is in the script that is missing. A script
 * element's error event does not bubble, so this listens while it is captured;
 * a chunk the entry imports fails the entry's element too. The reload can meet
 * the other pod again, so an address reloads a tab three times, the later ones
 * after a wait, and then never again: two builds answering in turn cannot loop.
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

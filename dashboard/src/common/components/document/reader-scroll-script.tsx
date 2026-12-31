import { useRouter } from "@tanstack/react-router";
import source from "./reader-scroll-script.js.txt?raw";

/** The script's text, for its test. */
// eslint-disable-next-line react-refresh/only-export-components -- as theme-script.tsx
export const readerScrollScript = source;

/**
 * Notes that the reader has taken over the page's scroll position, for
 * `pageHasPlace` (scroll-reset.ts). The server's page can be scrolled long
 * before it hydrates, and hydrating it scrolled back to the section its URL
 * names (w3-routine/350). A plain `#section` link followed meanwhile gives the
 * position back to that section.
 */
export function ReaderScrollScript() {
  const nonce = useRouter().options.ssr?.nonce;
  return (
    <script
      nonce={nonce}
      dangerouslySetInnerHTML={{ __html: readerScrollScript }}
    />
  );
}

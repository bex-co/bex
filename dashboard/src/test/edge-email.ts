// The addresses in `html` that Cloudflare's Email Address Obfuscation would
// rewrite, by its documented rule: an address in the page's text or in a
// link's href, outside <script>, <noscript>, <textarea>, <xmp> and <head>;
// every other attribute is left alone. A server render must have none
// (w6/341, `common/components/email-address.tsx`): the edge's decoder for
// them is refused by the script policy and breaks hydration (React #418).

const ADDRESS = /[\w.%+-]+@[a-z\d-]+(?:\.[a-z\d-]+)*\.[a-z]{2,}/gi;
const SKIPPED = "script, noscript, textarea, xmp";

export function edgeRewrittenAddresses(html: string): string[] {
  const root = new DOMParser().parseFromString(html, "text/html");
  const found: string[] = [];
  // The body alone: the edge leaves <head> alone.
  const walker = root.createTreeWalker(root.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (!node.parentElement?.closest(SKIPPED))
      found.push(...(node.textContent?.match(ADDRESS) ?? []));
  }
  for (const link of root.querySelectorAll("a[href]"))
    found.push(...(link.getAttribute("href")?.match(ADDRESS) ?? []));
  return found;
}

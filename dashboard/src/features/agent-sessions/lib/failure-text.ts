/**
 * A failure text without the HTML page a provider's error may carry (w9/m1195).
 * The driver now writes one sentence instead, but a session that failed before
 * it did, or whose error the driver could not classify, still stores the page.
 * bex-api's automation email drops it the same way (`automation_email.go`).
 */
const HTML_PAGE =
  /<(?:!doctype|html|head|body|title|meta|style|script|center|h1|div)\b/i;

export function withoutHtmlPage(text: string): string {
  const at = text.search(HTML_PAGE);
  return at < 0 ? text : `${text.slice(0, at)}[HTML page omitted]`;
}

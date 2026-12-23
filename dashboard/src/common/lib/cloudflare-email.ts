// Cloudflare's Email Address Obfuscation rewrites every address in a page's
// HTML: the text becomes <a class="__cf_email__" data-cfemail="<hex>">[email
// protected]</a>, a mailto link's href becomes /cdn-cgi/l/email-protection#<hex>,
// and the edge adds a decoder script among the body's own scripts. That script
// carries no nonce, so the script policy refuses it, and React would then
// hydrate markup it did not render (#418): the obfuscated addresses, and the
// refused decoder's tag where React expects its next script. The server's HTML
// holds no address (`common/components/email-address.tsx`), so the edge has
// nothing to rewrite; should one slip in, the router puts each address back
// and removes that tag before React hydrates, exactly as the decoder does when
// it runs. Without obfuscation there is nothing to do.

const PROTECTED_LINK = "/cdn-cgi/l/email-protection#";
const DECODER =
  'script[src*="/cdn-cgi/scripts/"][src$="/cloudflare-static/email-decode.min.js"]';
const HEX = /^(?:[0-9a-f]{2}){2,}$/i;

/** The address `hex` encodes: its first byte is the key the rest is XORed
 * with, and the bytes are the address's UTF-8 as it stood in the HTML.
 * Undefined for anything else, which is left alone. */
function decode(hex: string): string | undefined {
  if (!HEX.test(hex)) return undefined;
  const key = parseInt(hex.slice(0, 2), 16);
  const bytes = new Uint8Array((hex.length - 2) / 2);
  for (let i = 0; i < bytes.length; i++) {
    bytes[i] = parseInt(hex.slice(2 + i * 2, 4 + i * 2), 16) ^ key;
  }
  // The HTML text's character references (React writes `&` as `&amp;`) are
  // read as a textarea reads them: as text, never as markup.
  const text = document.createElement("textarea");
  text.innerHTML = new TextDecoder().decode(bytes);
  return text.value;
}

export function restoreCloudflareEmails(): void {
  for (const link of document.querySelectorAll(
    `a[href*="${PROTECTED_LINK}"]`,
  )) {
    const href = link.getAttribute("href") ?? "";
    const email = decode(
      href.slice(href.indexOf(PROTECTED_LINK) + PROTECTED_LINK.length),
    );
    if (email !== undefined) link.setAttribute("href", `mailto:${email}`);
  }
  for (const element of document.querySelectorAll(
    ".__cf_email__[data-cfemail]",
  )) {
    const email = decode(element.getAttribute("data-cfemail") ?? "");
    const parent = element.parentNode;
    if (email === undefined || !parent) continue;
    element.replaceWith(document.createTextNode(email));
    // One text node again where React rendered one ("Owner: qa@bex.co").
    parent.normalize();
  }
  for (const decoder of document.querySelectorAll(DECODER)) decoder.remove();
}

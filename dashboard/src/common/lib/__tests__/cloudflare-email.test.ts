import { afterEach, describe, expect, it } from "vitest";

import { restoreCloudflareEmails } from "../cloudflare-email";

/** What Cloudflare's edge writes for `html` (the address as the HTML has
 * it): a key byte, then each UTF-8 byte XORed with it, in hex. */
function obfuscate(html: string, key = 0x5a): string {
  const hex = (n: number) => n.toString(16).padStart(2, "0");
  return (
    hex(key) +
    [...new TextEncoder().encode(html)].map((b) => hex(b ^ key)).join("")
  );
}

function render(html: string): HTMLElement {
  document.body.innerHTML = html;
  return document.body;
}

afterEach(() => {
  document.body.innerHTML = "";
});

describe("restoreCloudflareEmails", () => {
  it("puts an obfuscated address back as the text React rendered", () => {
    const body = render(
      `<p>Owner: <a href="/cdn-cgi/l/email-protection" class="__cf_email__" data-cfemail="${obfuscate("qa@bex.co")}">[email&#160;protected]</a> (you)</p>`,
    );
    restoreCloudflareEmails();
    expect(body.innerHTML).toBe("<p>Owner: qa@bex.co (you)</p>");
    // One text node, as React rendered it: three in a row fail to hydrate.
    expect(body.querySelector("p")!.childNodes).toHaveLength(1);
  });

  it("reads non-ASCII addresses and character references as text", () => {
    const body = render(
      `<span><a class="__cf_email__" data-cfemail="${obfuscate("jürgen&amp;co@exämple.de", 0xc3)}">[email protected]</a></span>`,
    );
    restoreCloudflareEmails();
    expect(body.querySelector("span")!.textContent).toBe(
      "jürgen&co@exämple.de",
    );
    expect(body.querySelector("span")!.children).toHaveLength(0);
  });

  it("turns a protected link back into its mailto", () => {
    const body = render(
      `<a id="m" href="/cdn-cgi/l/email-protection#${obfuscate("billing@bex.co")}"><span class="__cf_email__" data-cfemail="${obfuscate("billing@bex.co")}">[email protected]</span></a>`,
    );
    restoreCloudflareEmails();
    const link = body.querySelector<HTMLAnchorElement>("#m")!;
    expect(link.getAttribute("href")).toBe("mailto:billing@bex.co");
    expect(link.innerHTML).toBe("billing@bex.co");
  });

  it("removes the decoder's tag, as the decoder does when it runs", () => {
    const decoder = `<script data-cfasync="false" src="/cdn-cgi/scripts/5c5dd728/cloudflare-static/email-decode.min.js"></script>`;
    const own = `<script nonce="n">window.ownScript = 1</script>`;
    const body = render(
      `<div><span><a class="__cf_email__" data-cfemail="${obfuscate("qa@bex.co")}">[email protected]</a></span></div><!--/$-->${decoder}${own}`,
    );
    restoreCloudflareEmails();
    expect(body.innerHTML).toBe(
      `<div><span>qa@bex.co</span></div><!--/$-->${own}`,
    );
  });

  it("inserts markup in an encoded address as text only", () => {
    const body = render(
      `<p><a class="__cf_email__" data-cfemail="${obfuscate("<img src=x onerror=alert(1)>@x.co")}">[email protected]</a></p>`,
    );
    restoreCloudflareEmails();
    expect(body.querySelector("img")).toBeNull();
    expect(body.querySelector("p")!.textContent).toBe(
      "<img src=x onerror=alert(1)>@x.co",
    );
  });

  it("leaves what is not Cloudflare's encoding alone", () => {
    const html = [
      `<a class="__cf_email__" data-cfemail="zz12">[email protected]</a>`,
      `<a class="__cf_email__" data-cfemail="5a3">[email protected]</a>`,
      `<a href="/cdn-cgi/l/email-protection#nothex">x</a>`,
      `<a href="mailto:qa@bex.co">qa@bex.co</a>`,
      `<span data-cfemail="${obfuscate("a@b.co")}">kept: no __cf_email__ class</span>`,
      `<script src="/assets/email-decode.min.js"></script>`,
      `<script src="/cdn-cgi/scripts/5c5dd728/cloudflare-static/rocket-loader.min.js"></script>`,
    ].join("");
    const body = render(html);
    restoreCloudflareEmails();
    expect(body.innerHTML).toBe(html);
  });
});

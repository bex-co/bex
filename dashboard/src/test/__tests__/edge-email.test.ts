import { describe, expect, it } from "vitest";
import { edgeRewrittenAddresses } from "@/test/edge-email";

describe("edgeRewrittenAddresses", () => {
  it("finds an address in text and in a link's href", () => {
    expect(
      edgeRewrittenAddresses(
        `<p>Owner: qa@bex.co<!-- --> (you)</p><a href="mailto:support@bex.co?subject=Hi">contact support</a>`,
      ),
    ).toEqual(["qa@bex.co", "support@bex.co"]);
  });

  it("passes what Cloudflare's obfuscation leaves alone", () => {
    expect(
      edgeRewrittenAddresses(
        [
          `<span data-email="qa@bex.co" title="qa@bex.co"></span>`,
          `<img alt="qa@bex.co" src="https://en.gravatar.com/avatar/x">`,
          `<script>self.$_TSR={user:"qa@bex.co"}</script>`,
          `<noscript>qa@bex.co</noscript><textarea>qa@bex.co</textarea>`,
          `<a href="/settings">@bex</a><p>ssh into srv-1 at ssh.oregon.bex.co</p>`,
        ].join(""),
      ),
    ).toEqual([]);
  });
});

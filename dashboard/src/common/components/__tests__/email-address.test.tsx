import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { EmailText, MailtoLink } from "@/common/components/email-address";
import { SupportLink } from "@/common/components/support-link";
import { withSupport } from "@/common/lib/with-support";
import { MemberIdentity } from "@/features/team/components/member-controls";
import { PlanPicker } from "@/features/workspaces/components/plan-picker";
import { WebhookCreatorFrame } from "@/features/webhooks/components/webhook-created-by-line";
import { edgeRewrittenAddresses } from "@/test/edge-email";
import { hydrateAcrossEnvironments } from "@/test/hydration";

// w6/341: Cloudflare's edge rewrote the addresses in these pages' server HTML
// and added a decoder the script policy refuses, which broke hydration (React
// #418) on a Postgres's Info page, New Workspace, a workspace's settings and an
// organization's Members.

async function serverThenHydrated(node: React.ReactElement) {
  let hydrated = "";
  const probe = await hydrateAcrossEnvironments(() => node, {
    inspect: (container) => {
      hydrated = container.innerHTML;
    },
  });
  return { ...probe, hydrated };
}

describe("MailtoLink", () => {
  it("leaves the address out of the server's HTML and links it once hydrated", async () => {
    const probe = await serverThenHydrated(
      <MailtoLink href="mailto:support@bex.co?subject=Hi">Mail us</MailtoLink>,
    );
    expect(probe.html).not.toContain("@");
    expect(probe.recovered).toEqual([]);
    expect(probe.hydrated).toContain('href="mailto:support@bex.co?subject=Hi"');
  });

  it("is an ordinary link in a client render", () => {
    render(<MailtoLink href="mailto:hello@bex.co">Get in touch</MailtoLink>);
    expect(screen.getByRole("link", { name: "Get in touch" })).toHaveAttribute(
      "href",
      "mailto:hello@bex.co",
    );
  });
});

describe("EmailText", () => {
  it("shows the address from an attribute until hydration, then as text", async () => {
    const probe = await serverThenHydrated(
      <p>
        <EmailText className="truncate" title="qa@bex.co">
          qa@bex.co
        </EmailText>
      </p>,
    );
    expect(edgeRewrittenAddresses(probe.html)).toEqual([]);
    expect(probe.html).toContain('data-email="qa@bex.co"');
    expect(probe.html).toContain("before:content-[attr(data-email)]");
    expect(probe.recovered).toEqual([]);
    expect(probe.hydrated).toBe(
      '<p><span title="qa@bex.co" class="truncate">qa@bex.co</span></p>',
    );
  });
});

describe("pages whose server HTML held an address", () => {
  it.each([
    ["a Postgres's logical replication note", <SupportLink subject="s" />],
    [
      "a message with a support link",
      <p>{withSupport((values) => `Then ${values.support}.`)}</p>,
    ],
    [
      "a workspace's Team row",
      <MemberIdentity identity="qa@bex.co" isSelf selfMarker="suffix" />,
    ],
    [
      "an organization's Members row",
      <MemberIdentity
        identity="qa@bex.co"
        isSelf={false}
        details={{ href: "#usr-1", open: () => {} }}
      />,
    ],
    [
      "New Workspace's Enterprise card",
      <PlanPicker selected="hobby" onSelect={() => {}} />,
    ],
    ["a webhook's loading frame", <WebhookCreatorFrame />],
  ])("%s keeps it out and hydrates cleanly", async (_, node) => {
    const probe = await serverThenHydrated(node);
    expect(edgeRewrittenAddresses(probe.html)).toEqual([]);
    expect(probe.recovered).toEqual([]);
    expect(probe.hydrated).toMatch(/@(bex\.co|example\.com)/);
  });
});

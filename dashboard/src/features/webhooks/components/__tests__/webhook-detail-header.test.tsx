import { describe, it, expect, vi } from "vitest";
import { act, render, screen, within } from "@testing-library/react";
import type { WorkspaceSubject } from "@/common/hooks/use-workspace-subject-label";
import { WebhookDetailHeader } from "@/features/webhooks/components/webhook-detail-header";
import type { WebhookEndpointView } from "@/features/webhooks/types";
import i18n from "@/i18n/init";
import { stubGravatar } from "@/test/gravatar";
import { hydrateAcrossBoundary } from "@/test/hydration";

vi.mock("@/config/config", () => ({
  config: { apiBaseUrl: "https://api.bex.test" },
}));

// The back button is a router <Link>; the header itself never navigates in
// these tests, so a bare anchor stands in.
vi.mock("@tanstack/react-router", () => ({
  Link: ({
    children,
    to,
    ...props
  }: React.ComponentProps<"a"> & { to?: string }) => (
    <a href={to} {...props}>
      {children}
    </a>
  ),
}));

function endpoint(
  overrides: Partial<WebhookEndpointView> = {},
): WebhookEndpointView {
  return {
    id: "whe-1",
    name: "deploy alerts",
    url: "https://example.com/hook",
    eventTypes: ["deploy_started"],
    enabled: true,
    disabledReason: "",
    secret: "",
    // Zone-less input parses as local time, so the long-form date holds in
    // any runner TZ.
    createdAt: "2026-07-16T12:00:00",
    createdBy: "alice@example.com",
    ...overrides,
  };
}

describe("WebhookDetailHeader", () => {
  it("shows the provenance line with the long-form created date", () => {
    render(<WebhookDetailHeader endpoint={endpoint()} />);
    expect(screen.getByTestId("webhook-provenance")).toHaveTextContent(
      "Created by alice@example.com on July 16, 2026",
    );
  });

  it("drops the creator but keeps the date when the API recorded none", () => {
    render(<WebhookDetailHeader endpoint={endpoint({ createdBy: "" })} />);
    expect(screen.getByText("Created on July 16, 2026")).toBeInTheDocument();
  });

  // w21/022: the link's accessible name carries the visible state.
  it("names the status link with the state and translates a known reason", () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({
          enabled: false,
          disabledReason:
            "disabled automatically after repeated delivery failures",
        })}
      />,
    );
    const link = screen.getByRole("link", { name: "Status: Disabled" });
    expect(link.querySelector("[data-slot=badge]")).toHaveAttribute(
      "title",
      "Disabled automatically after repeated delivery failures.",
    );
  });

  it("shows no reason for a manual disable", () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({
          enabled: false,
          disabledReason: "disabled manually",
        })}
      />,
    );
    const link = screen.getByRole("link", { name: "Status: Disabled" });
    expect(link.querySelector("[data-slot=badge]")).not.toHaveAttribute(
      "title",
    );
  });

  it("omits the provenance line entirely without a created date", () => {
    render(<WebhookDetailHeader endpoint={endpoint({ createdAt: null })} />);
    expect(screen.queryByText(/^Created/)).not.toBeInTheDocument();
  });

  it("links the destination and settings status and uses human event labels", () => {
    render(<WebhookDetailHeader endpoint={endpoint()} />);
    expect(
      screen.getByRole("link", { name: "Status: Enabled" }),
    ).toHaveAttribute("href", "/webhook/$webhookId/settings");
    expect(screen.getByRole("link", { name: endpoint().url })).toHaveAttribute(
      "href",
      endpoint().url,
    );
    expect(screen.getByText("Deploy Started")).toBeInTheDocument();
    expect(screen.queryByText("deploy_started")).not.toBeInTheDocument();
  });

  it("shows a destination that is not a web URL as text, never as a link", () => {
    const url = "ftp://example.com/hook";
    render(<WebhookDetailHeader endpoint={endpoint({ url })} />);
    expect(screen.getByText(url).closest("a")).toBeNull();
  });

  it("renders an empty stored event filter as future-inclusive All events", () => {
    render(<WebhookDetailHeader endpoint={endpoint({ eventTypes: [] })} />);
    expect(screen.getByText("All events")).toBeInTheDocument();
  });

  it("uses the resolved creator identity instead of the stored subject", () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-ada" })}
        creator={member("alice@example.com", "/v1/avatars/a1")}
      />,
    );
    expect(screen.getByTestId("webhook-provenance")).toHaveTextContent(
      "Created by alice@example.com on July 16, 2026",
    );
    expect(screen.queryByText(/identity-123/)).not.toBeInTheDocument();
  });
});

// w1/m756: the provenance line draws the creator as Render's header does:
// "Created by", their avatar at 20 px and their email, then "on <date>". The
// avatar is a current member's upload, else their Gravatar, else their
// monogram; a creator the roster does not resolve has no avatar.
function member(
  email: string,
  avatarURL: string | null = null,
): WorkspaceSubject {
  return {
    label: email,
    member: {
      __typename: "WorkspaceMember",
      subject: "kratos-1",
      userId: "usr-1",
      email,
      role: "developer",
      createdAt: null,
      mfaEnabled: false,
      identityResolved: true,
      isSelf: false,
      isOwner: false,
      avatarDownload: avatarURL
        ? { __typename: "PresignedDownload", url: avatarURL }
        : null,
    } as WorkspaceSubject["member"],
    pending: false,
  };
}

describe("WebhookDetailHeader — the creator's avatar (w1/m756)", () => {
  const gravatar = stubGravatar();

  it("puts the creator's upload between 'Created by' and their email", () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-ada" })}
        creator={member("alice@example.com", "/v1/avatars/a1")}
      />,
    );
    const line = screen.getByTestId("webhook-provenance");
    const img = within(line).getByRole("img", {
      name: "User-uploaded Avatar for alice@example.com",
    });
    expect(img).toHaveClass("size-5");
    expect(line.textContent?.indexOf("Created by")).toBeLessThan(
      line.textContent!.indexOf("alice@example.com"),
    );
    expect(gravatar.probes).toEqual([]);
  });

  it("keeps each language's word order around the creator", async () => {
    await i18n.changeLanguage("zh");
    try {
      render(
        <WebhookDetailHeader
          endpoint={endpoint({ createdBy: "usr-ada" })}
          creator={member("alice@example.com", "/v1/avatars/a1")}
        />,
      );
      const line = screen.getByTestId("webhook-provenance");
      // "由 {creator} 创建于 {date}": the creator, avatar first, in the middle.
      expect(line).toHaveTextContent(/^由\s*alice@example\.com\s*创建于/);
      expect(within(line).getByRole("img")).toBeInTheDocument();
    } finally {
      await i18n.changeLanguage("en");
    }
  });

  it("shows the creator's Gravatar when they have no upload", async () => {
    gravatar.answer(true);
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-ada" })}
        creator={member("alice@example.com")}
      />,
    );
    expect(
      await screen.findByRole("img", {
        name: "Gravatar for alice@example.com",
      }),
    ).toBeInTheDocument();
  });

  it("shows the creator's monogram when they have neither", async () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-ada" })}
        creator={member("alice@example.com")}
      />,
    );
    await act(async () => {});
    const line = screen.getByTestId("webhook-provenance");
    expect(line.querySelector('[data-slot="monogram"]')).toHaveTextContent("A");
    expect(gravatar.probes).toHaveLength(1);
  });

  it("holds the avatar's circle while the roster loads", () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-ada" })}
        creator={{ label: "…", member: null, pending: true }}
      />,
    );
    expect(screen.getByTestId("subject-avatar-placeholder")).toHaveClass(
      "size-5",
    );
  });

  it("names an unresolved creator by its stored value, with no avatar and no Gravatar request", async () => {
    render(
      <WebhookDetailHeader
        endpoint={endpoint({ createdBy: "usr-gone" })}
        creator={{ label: "kratos-gone", member: null, pending: false }}
      />,
    );
    await act(async () => {});
    const line = screen.getByTestId("webhook-provenance");
    expect(line).toHaveTextContent("Created by kratos-gone on July 16, 2026");
    expect(line.querySelector("img, [data-slot='monogram']")).toBeNull();
    expect(gravatar.probes).toEqual([]);
  });
});

// Before hydration the viewer's local date is unknown (w6/m107), so the line
// holds its place: invisible under a bar, with a sample creator and the
// creation's UTC day, the same markup on the server and in the browser.
describe("WebhookDetailHeader — before hydration (w1/m756)", () => {
  it("holds the Created by line's place and hydrates without a mismatch", () => {
    const { html, recovered } = hydrateAcrossBoundary(
      <WebhookDetailHeader
        endpoint={endpoint({
          createdBy: "usr-ada",
          createdAt: "2026-07-16T12:00:00Z",
        })}
        creator={member("alice@example.com", "/v1/avatars/a1")}
      />,
      { serverNow: Date.now(), clientNow: Date.now() },
    );
    expect(html).toContain('data-slot="skeleton"');
    expect(html).toContain("someone@example.com");
    expect(html).toContain("July 16, 2026");
    expect(html).not.toContain("alice@example.com");
    expect(html).not.toContain('data-testid="webhook-provenance"');
    expect(recovered).toEqual([]);
  });
});

import {
  describe,
  it,
  expect,
  vi,
  afterEach,
  beforeEach,
  beforeAll,
} from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { CustomDomainView } from "@/features/services/types";
import type { AddDomainError } from "@/features/services/hooks/use-custom-domains";
import { PlainLink } from "@/test/mocks/router-link";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { CustomDomainCreateEligibilityReason } from "@/graphql/definitions";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import type { WorkspaceView } from "@/features/workspaces/types";
import { CUSTOM_DOMAINS_DOCS_URL } from "@/features/services/components/custom-domain-allowance";

// Drive the section by mocking the feature hooks — the same pattern as the
// env-vars panel test. The query hook is a vi.fn so each test picks the data;
// the mutation hook returns spies we assert on.
const mockUseCustomDomains = vi.fn();
const mockAddDomain = vi.fn();
const mockDeleteDomain = vi.fn();
const mockVerifyDomain = vi.fn();
const mockClearAddError = vi.fn();
let mockAddError: AddDomainError | null = null;

// The section renders on its own, with no router around it.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: PlainLink,
}));

vi.mock(
  "@/features/services/hooks/use-custom-domains",
  async (importOriginal) => {
    const actual =
      await importOriginal<
        typeof import("@/features/services/hooks/use-custom-domains")
      >();
    return {
      ...actual,
      useCustomDomains: (...a: unknown[]) => mockUseCustomDomains(...a),
      useCustomDomainMutations: () => ({
        addDomain: mockAddDomain,
        addError: mockAddError,
        clearAddError: mockClearAddError,
        deleteDomain: mockDeleteDomain,
        verifyDomain: mockVerifyDomain,
        busy: false,
      }),
    };
  },
);

// The workspace's custom-domain reads (w4/m967): allowed and below the
// plan's limit unless a test says otherwise.
const mockUseCustomDomainOwner = vi.fn();
const mockUseCustomDomainCounts = vi.fn();
vi.mock(
  "@/features/services/hooks/use-custom-domain-owner",
  async (importOriginal) => ({
    ...(await importOriginal<
      typeof import("@/features/services/hooks/use-custom-domain-owner")
    >()),
    useCustomDomainOwner: (...a: unknown[]) => mockUseCustomDomainOwner(...a),
    useCustomDomainCountsByService: (...a: unknown[]) =>
      mockUseCustomDomainCounts(...a),
  }),
);

import { CustomDomainsSection } from "@/features/services/components/custom-domains-section";

function domainsResult(
  domains: CustomDomainView[],
  over: Partial<{ loading: boolean; error: Error | undefined }> = {},
) {
  return {
    domains,
    loading: false,
    error: undefined,
    refetch: vi.fn().mockResolvedValue(domains),
    ...over,
  };
}

const verifiedDomain: CustomDomainView = {
  name: "www.example.com",
  domainType: "subdomain",
  dnsVerified: true,
  verificationReason: null,
  certificateVerified: true,
  active: true,
  redirectForName: null,
  certificateReason: null,
  dnsRecord: { type: "CNAME", name: "www", value: "web.onbex.co" },
};

const pendingDomain: CustomDomainView = {
  name: "api.example.com",
  domainType: "subdomain",
  dnsVerified: false,
  verificationReason: null,
  certificateVerified: false,
  active: false,
  redirectForName: null,
  certificateReason: null,
  dnsRecord: { type: "CNAME", name: "api", value: "web.onbex.co" },
};

// w6/m23: an auto-paired www<->apex pair, as ListDomains returns after AddDomain
// auto-adds the sibling.
const apexDomain: CustomDomainView = {
  name: "foo.com",
  domainType: "apex",
  dnsVerified: false,
  verificationReason: null,
  certificateVerified: false,
  active: false,
  redirectForName: null,
  certificateReason: null,
  dnsRecord: { type: "ALIAS", name: "@", value: "web.onbex.co" },
};

// The routed state of a pair fixture: DNS verified and certificate issued,
// the only state whose delete removes serving routes and certificates.
function verifiedPair(domain: CustomDomainView): CustomDomainView {
  return {
    ...domain,
    dnsVerified: true,
    certificateVerified: true,
    active: true,
  };
}

const wwwSiblingDomain: CustomDomainView = {
  name: "www.foo.com",
  domainType: "subdomain",
  dnsVerified: false,
  verificationReason: null,
  certificateVerified: false,
  active: false,
  redirectForName: "foo.com",
  certificateReason: null,
  dnsRecord: { type: "CNAME", name: "www", value: "web.onbex.co" },
};

// Radix's DropdownMenu relies on pointer-capture APIs jsdom doesn't implement.
beforeAll(() => {
  if (!Element.prototype.hasPointerCapture) {
    Element.prototype.hasPointerCapture = () => false;
  }
  if (!Element.prototype.releasePointerCapture) {
    Element.prototype.releasePointerCapture = () => {};
  }
});

beforeEach(() => {
  mockUseCustomDomains.mockReset();
  mockAddDomain
    .mockReset()
    .mockResolvedValue({ primary: pendingDomain, sibling: null });
  mockDeleteDomain.mockReset().mockResolvedValue(true);
  mockVerifyDomain.mockReset().mockResolvedValue(pendingDomain);
  mockClearAddError.mockReset();
  mockAddError = null;
  mockUseCustomDomainOwner.mockReset().mockReturnValue({
    refusal: null,
    limitReached: null,
    refetch: vi.fn(),
  });
  mockUseCustomDomainCounts
    .mockReset()
    .mockReturnValue({ services: [], hasMore: false });
});

describe("CustomDomainsSection", () => {
  it("renders the empty state when there are no domains", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByText("No custom domains")).toBeInTheDocument();
  });

  it("lists domains with an external link and both status badges", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    const link = screen.getByRole("link", { name: /www\.example\.com/ });
    expect(link).toHaveAttribute("href", "https://www.example.com");
    // verified => "Verified"; active => "Active"
    expect(screen.getByText("Verified")).toBeInTheDocument();
    expect(screen.getByText("Active")).toBeInTheDocument();
  });

  it("shows Pending in both columns for an unverified domain", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...verifiedDomain,
          name: "api.example.com",
          dnsVerified: false,
          certificateVerified: false,
          active: false,
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getAllByText("Pending")).toHaveLength(2);
  });

  it("shows DNS verified while certificate activation is pending", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...verifiedDomain,
          certificateVerified: false,
          active: false,
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByText("Verified")).toBeInTheDocument();
    expect(screen.getByText("Pending")).toBeInTheDocument();
  });

  it("keeps certificate verification distinct from inactive serving", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...verifiedDomain, active: false }]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getAllByText("Verified")).toHaveLength(2);
    expect(screen.queryByText("Active")).not.toBeInTheDocument();
  });

  it("renders the error state when the query fails", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([], { error: new Error("boom") }),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(
      screen.getByText("Couldn't load custom domains"),
    ).toBeInTheDocument();
  });

  it("opens the add dialog and submits a valid FQDN", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "shop.example.com");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    await waitFor(() =>
      expect(mockAddDomain).toHaveBeenCalledWith("shop.example.com"),
    );
  });

  it("shows the server's rejection reason inline in the add dialog", async () => {
    // The server refused the add (e.g. a wildcard). The dialog stays open and
    // shows *why* persistently — not just a transient toast that vanishes.
    mockAddError = { message: "Wildcard hostnames are not allowed" };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    const alert = within(dialog).getByRole("alert");
    expect(alert).toHaveTextContent("Wildcard hostnames are not allowed");
    // The dialog stays on the input step (not swapped to the DNS-record step).
    expect(within(dialog).getByLabelText("Name")).toBeInTheDocument();
  });

  // w2/099: Render's sentence, the holder linked to its page.
  it("links the service in the workspace that already holds the domain", async () => {
    mockAddError = {
      holder: { serviceId: "srv-holder", serviceName: "Holder Site" },
    };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    const alert = within(dialog).getByRole("alert");
    expect(alert).toHaveTextContent(
      "This domain is already in use on Holder Site. Please delete it from that service and try again.",
    );
    expect(
      within(alert).getByRole("link", { name: "Holder Site" }),
    ).toHaveAttribute("href", "/services/srv-holder");
  });

  // w33/m919: a billing refusal says why and links the Billing page, where
  // enforcement is settled or a payment method added.
  it("links the Billing page after a billing refusal", async () => {
    mockAddError = {
      message: "Workspace billing enforcement is active",
      billing: true,
    };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const alert = within(await screen.findByRole("dialog")).getByRole("alert");
    expect(alert).toHaveTextContent(
      "Workspace billing enforcement is active Open Billing",
    );
    expect(
      within(alert).getByRole("link", { name: "Open Billing" }),
    ).toHaveAttribute("href", "/billing");
  });

  // A holder in another workspace is never named: today's line, no link.
  it("keeps the unlinked line when bex-api names no holder", async () => {
    mockAddError = {
      message: "shop.example.com is already in use by another service",
    };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const alert = within(await screen.findByRole("dialog")).getByRole("alert");
    expect(alert).toHaveTextContent(
      "shop.example.com is already in use by another service",
    );
    expect(within(alert).queryByRole("link")).not.toBeInTheDocument();
  });

  it("clears the server error when the domain input changes", async () => {
    mockAddError = { message: "Wildcard hostnames are not allowed" };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "a");
    expect(mockClearAddError).toHaveBeenCalled();
  });

  it("rejects a malformed hostname without calling the mutation", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "not a domain");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(screen.getByText(/Enter a valid domain/)).toBeInTheDocument();
    expect(mockAddDomain).not.toHaveBeenCalled();
  });

  // w21/048: the dialog's pre-check sends every name bex-api accepts that a
  // person really owns, a wildcard included (w4/m326).
  it.each([
    ["qa-20261110.example.xn--p1ai", "qa-20261110.example.xn--p1ai"],
    ["qa-20261110.example.com.", "qa-20261110.example.com"],
    ["  www.example.com  ", "www.example.com"],
    ["*.example.com", "*.example.com"],
  ])("sends %j as %j", async (typed, sent) => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), typed);
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(screen.queryByText(/Enter a valid domain/)).toBeNull();
    expect(mockAddDomain).toHaveBeenCalledWith(sent);
  });

  // w4/m326: a wildcard needs Render's two records, the CNAME at * and the
  // _acme-challenge delegation its certificate is issued through.
  it("shows a wildcard's two records", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...pendingDomain,
          name: "*.example.com",
          dnsRecord: { type: "CNAME", name: "*", value: "web.onbex.co" },
          challengeRecord: {
            type: "CNAME",
            name: "_acme-challenge",
            value: "web.verify.onbex.co",
          },
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getAllByText("CNAME")).toHaveLength(2);
    expect(screen.getByText("*")).toBeInTheDocument();
    expect(screen.getByText("_acme-challenge")).toBeInTheDocument();
    expect(screen.getByText("web.verify.onbex.co")).toBeInTheDocument();
    expect(
      screen.getByText(/A wildcard domain also needs this record/),
    ).toBeInTheDocument();
    // Each copy button names its record (w4/482).
    expect(
      screen.getByRole("button", {
        name: "Copy CNAME host for *.example.com (_acme-challenge)",
      }),
    ).toBeDefined();
  });

  // w22/051: https://*.example.com is an invalid browser URL; wildcard rows
  // render as plain text while concrete hosts stay linked.
  it("renders wildcard domains without an anchor tag while keeping concrete domains linked", () => {
    const wildcardDomain: CustomDomainView = {
      ...verifiedDomain,
      name: "*.example.com",
      dnsRecord: { type: "CNAME", name: "*", value: "web.onbex.co" },
      challengeRecord: {
        type: "CNAME",
        name: "_acme-challenge",
        value: "web.verify.onbex.co",
      },
    };
    mockUseCustomDomains.mockReturnValue(
      domainsResult([wildcardDomain, verifiedDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getByText("*.example.com")).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: /\*\.example\.com/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByText("*.example.com").closest("a")).toBeNull();

    const concreteLink = screen.getByRole("link", {
      name: /www\.example\.com/,
    });
    expect(concreteLink).toHaveAttribute("href", "https://www.example.com");
  });

  it("shows exactly one traffic record for an unverified domain — no TXT step", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    // Pending rows open by default, revealing the DNS-setup panel + record.
    expect(screen.getByText("DNS setup")).toBeInTheDocument();
    expect(screen.getByText("CNAME")).toBeInTheDocument();
    // The Host is zone-relative (w4/092) — never an FQDN beside a label.
    expect(screen.getByText("api")).toBeInTheDocument();
    expect(screen.getByText(/in the example\.com zone/)).toBeInTheDocument();
    expect(screen.getByText("web.onbex.co")).toBeInTheDocument();
    // Render parity (w5/m137): no ownership TXT anywhere in the panel.
    expect(document.body.textContent).not.toContain("TXT");
    expect(document.body.textContent).not.toContain("_bex-challenge");
    expect(document.body.textContent).not.toContain("bex-domain-verification");
    // Verb-shaped, type-discriminated copy names (m101/t014) — not bare "Host"/"Target".
    expect(
      screen.getByRole("button", {
        name: "Copy CNAME host for api.example.com",
      }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Copy CNAME target for api.example.com",
      }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Host" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Target" }),
    ).not.toBeInTheDocument();
  });

  // w6/237: Render's DNS guides tell tenants to remove existing AAAA records
  // for every domain kind (subdomain, apex, wildcard), and the post-add dialog
  // shares DnsRecordFields with the per-row panel.
  it.each([
    ["subdomain", pendingDomain],
    ["apex", { ...apexDomain, edgeAddresses: ["203.0.113.10"] }],
    [
      "wildcard",
      {
        ...pendingDomain,
        name: "*.example.com",
        dnsRecord: { type: "CNAME", name: "*", value: "web.onbex.co" },
        challengeRecord: {
          type: "CNAME",
          name: "_acme-challenge",
          value: "web.verify.onbex.co",
        },
      },
    ],
  ])(
    "tells the user to remove existing AAAA records for %s domains",
    (_, domain) => {
      mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
      render(<CustomDomainsSection serviceId="web" />);
      const hint = screen.getByText(
        /Remove any existing AAAA \(IPv6\) records/,
      );
      expect(hint).toBeInTheDocument();
    },
  );

  // w21/m618: the CAA values both of bex's CAs need, as Render's
  // custom-domains page and the bex-domains CLI skill give them.
  it("names the CAA values for both certificate authorities", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    render(<CustomDomainsSection serviceId="web" />);
    const hint = screen.getByText(/If your domain has CAA records/);
    expect(hint).toHaveTextContent("letsencrypt.org");
    expect(hint).toHaveTextContent("pki.goog");
    expect(hint).toHaveTextContent("issuewild");
  });

  it("shows apex guidance for an apex domain", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          name: "example.com",
          domainType: "apex",
          dnsVerified: false,
          verificationReason: null,
          certificateVerified: false,
          active: false,
          redirectForName: null,
          certificateReason: null,
          dnsRecord: { type: "ALIAS", name: "@", value: "web.onbex.co" },
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByText("ALIAS")).toBeInTheDocument();
    expect(
      screen.getByText(/Apex domains can't use a plain CNAME/),
    ).toBeInTheDocument();
    expect(screen.getByText(/in the example\.com zone/)).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("_bex-challenge");
  });

  it("shows the committed edge address as the apex's A record, with no change warning (w4/740)", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          name: "example.com",
          domainType: "apex",
          dnsVerified: false,
          verificationReason: null,
          certificateVerified: false,
          active: false,
          redirectForName: null,
          certificateReason: null,
          dnsRecord: { type: "ALIAS", name: "@", value: "web.onbex.co" },
          edgeAddresses: ["203.0.113.10"],
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(
      screen.getByText(
        "No ALIAS/ANAME or CNAME flattening? Create this A record for @ instead. It points your root domain to bex's load balancer IP.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByText("203.0.113.10")).toBeInTheDocument();
    expect(screen.getAllByText("A")).toHaveLength(1);
    // Render's 216.24.57.1 is a committed address, and so is bex's: nothing
    // tells the tenant it can change or to resolve the target themselves.
    expect(document.body.textContent).not.toMatch(/can change|resolves to/);
  });

  it("shows no A record for an apex when no edge address is committed (w4/740)", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...apexDomain, edgeAddresses: [] }]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByText("ALIAS")).toBeInTheDocument();
    expect(screen.queryByText("A")).not.toBeInTheDocument();
    expect(
      screen.queryByText(/No ALIAS\/ANAME or CNAME flattening/),
    ).not.toBeInTheDocument();
  });

  it("names every DNS copy button by its domain and edge address (w4/482)", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        pendingDomain,
        { ...apexDomain, edgeAddresses: ["203.0.113.10"] },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);
    const names = screen
      .getAllByRole("button", { name: /^Copy .* (host|target) for / })
      .map((b) => b.getAttribute("aria-label") ?? b.textContent ?? "");
    // CNAME + ALIAS + the A row, each with a host and a target button.
    expect(names).toHaveLength(6);
    expect(new Set(names).size).toBe(names.length);
    expect(names).toContain("Copy A target for foo.com (203.0.113.10)");
    expect(names).toContain("Copy ALIAS host for foo.com");
  });

  it("shows exactly two traffic records total for an unverified apex+www pair", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    // Both pending rows are open; each shows its single traffic record, and
    // no cross-domain TXT bookkeeping is mentioned anywhere.
    expect(screen.getByText("ALIAS")).toBeInTheDocument();
    expect(screen.getByText("CNAME")).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("TXT");
    expect(document.body.textContent).not.toContain("bex-domain-verification");
    expect(screen.getAllByText("web.onbex.co")).toHaveLength(2);
  });

  it("re-checks a pending domain from the DNS panel", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    // The button names its domain (w4/540).
    await user.click(
      screen.getByRole("button", { name: "Re-check api.example.com" }),
    );
    await waitFor(() =>
      expect(mockVerifyDomain).toHaveBeenCalledWith("api.example.com"),
    );
  });

  it("shows the DNS record after adding a domain", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "api.example.com");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    // The dialog swaps to the DNS-record step (mockAddDomain resolves a domain view).
    expect(
      await within(dialog).findByText("Domain added — set up DNS"),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("web.onbex.co")).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Remove any existing AAAA \(IPv6\) records/),
    ).toBeInTheDocument();
    expect(dialog.textContent).not.toContain("_bex-challenge");
    expect(dialog.textContent).not.toContain("TXT");
  });

  it("shows DNS instructions for both halves of an auto-paired add (w6/m23)", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    mockAddDomain.mockResolvedValue({
      primary: apexDomain,
      sibling: wwwSiblingDomain,
    });
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "foo.com");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(
      await within(dialog).findByText(
        "www.foo.com was added automatically and redirects to foo.com — set up its DNS too",
      ),
    ).toBeInTheDocument();
    // Both records' host fields are shown: "@" for the apex, "www" for the sibling.
    expect(within(dialog).getByText("@")).toBeInTheDocument();
    expect(within(dialog).getByText("www")).toBeInTheDocument();
  });

  // w3-routine/216: the post-add DNS modal must widen from sm:max-w-lg to
  // sm:max-w-2xl, and DnsRecordFieldsRow must size Type/Host/Target
  // proportionally via @container rather than equal-third viewport lg:grid-cols-3.
  it("widens the add dialog to sm:max-w-2xl on the DNS step and resets when reopened (w3-routine/216)", async () => {
    const longTargetDomain: CustomDomainView = {
      ...pendingDomain,
      name: "qa-20261208-clip.example.com",
      dnsRecord: {
        type: "CNAME",
        name: "qa-20261208-clip",
        value: "qa-20261208-web.onbex.co",
      },
    };
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    mockAddDomain.mockResolvedValue({
      primary: longTargetDomain,
      sibling: null,
    });
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveClass("sm:max-w-lg");
    expect(dialog).not.toHaveClass("sm:max-w-2xl");

    await user.type(
      within(dialog).getByLabelText("Name"),
      "qa-20261208-clip.example.com",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(
      await within(dialog).findByText("Domain added — set up DNS"),
    ).toBeInTheDocument();
    expect(dialog).toHaveClass("sm:max-w-2xl");
    expect(dialog).not.toHaveClass("sm:max-w-lg");

    const targetCode = within(dialog).getByText("qa-20261208-web.onbex.co");
    const recordField = targetCode.closest("div.space-y-1");
    expect(recordField).not.toBeNull();
    expect(recordField).toHaveClass("min-w-0");

    const recordRow = recordField!.parentElement;
    expect(recordRow).toHaveClass(
      "grid",
      "grid-cols-1",
      "@xl:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1.75fr)]",
    );
    expect(recordRow).not.toHaveClass("lg:grid-cols-3");
    expect(recordRow!.parentElement).toHaveClass("@container", "min-w-0");

    await user.click(within(dialog).getByRole("button", { name: "Done" }));
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const reopened = await screen.findByRole("dialog");
    expect(reopened).toHaveClass("sm:max-w-lg");
    expect(reopened).not.toHaveClass("sm:max-w-2xl");
  });

  it("uses @container proportional columns for CNAME, ALIAS/A, and wildcard TXT rows in both table and modal (w3-routine/216)", async () => {
    const apexWithFallback: CustomDomainView = {
      ...apexDomain,
      edgeAddresses: ["203.0.113.10"],
    };
    const wildcardTxtDomain: CustomDomainView = {
      ...pendingDomain,
      name: "*.example.com",
      dnsRecord: {
        type: "CNAME",
        name: "*",
        value: "qa-20261208-web.onbex.co",
      },
      challengeRecord: {
        type: "TXT",
        name: "_acme-challenge",
        value: "acme-validation-token-value-1234567890",
      },
    };
    mockUseCustomDomains.mockReturnValue(
      domainsResult([pendingDomain, apexWithFallback, wildcardTxtDomain]),
    );
    mockAddDomain.mockResolvedValue({
      primary: wildcardTxtDomain,
      sibling: apexWithFallback,
    });
    const user = userEvent.setup();
    const { container } = render(<CustomDomainsSection serviceId="web" />);

    function assertProportionalRows(
      root: ParentNode,
      expectedTargets: string[],
    ) {
      for (const target of expectedTargets) {
        const codes = Array.from(root.querySelectorAll("code")).filter(
          (el) => el.textContent === target,
        );
        expect(codes.length).toBeGreaterThan(0);
        for (const code of codes) {
          const field = code.closest("div.space-y-1");
          expect(field).not.toBeNull();
          expect(field).toHaveClass("min-w-0");
          const row = field!.parentElement!;
          expect(row).toHaveClass(
            "grid",
            "grid-cols-1",
            "@xl:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1.75fr)]",
          );
          expect(row).not.toHaveClass("lg:grid-cols-3");
          expect(row.parentElement).toHaveClass("@container", "min-w-0");
          // All three fields (Type, Host, Target) keep min-w-0 inside the grid.
          expect(row.children).toHaveLength(3);
          for (const child of Array.from(row.children)) {
            expect(child).toHaveClass("min-w-0");
          }
        }
      }
      expect(root.querySelector(".lg\\:grid-cols-3")).toBeNull();
    }

    // Expanded table rows: CNAME, ALIAS, A fallback, and wildcard TXT.
    assertProportionalRows(container, [
      "web.onbex.co",
      "203.0.113.10",
      "qa-20261208-web.onbex.co",
      "acme-validation-token-value-1234567890",
    ]);

    // Post-add modal with primary wildcard (CNAME + TXT) and sibling apex (ALIAS + A).
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Name"), "*.example.com");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );
    expect(
      await within(dialog).findByText("Domain added — set up DNS"),
    ).toBeInTheDocument();
    expect(dialog).toHaveClass("sm:max-w-2xl");
    assertProportionalRows(dialog, [
      "qa-20261208-web.onbex.co",
      "acme-validation-token-value-1234567890",
      "web.onbex.co",
      "203.0.113.10",
    ]);
  });

  // w4/436: each row's controls name their own domain, so a screen-reader or
  // voice-control user can pick the domain to inspect or delete.
  it("names each row's DNS toggle and actions menu after its domain", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    for (const name of ["foo.com", "www.foo.com"]) {
      expect(
        screen.getByRole("button", { name: `Show DNS setup for ${name}` }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: `Actions for ${name}` }),
      ).toBeInTheDocument();
    }
  });

  it("marks the redirecting sibling and canonical rows (w6/m30)", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getByText("www.foo.com redirects here")).toBeInTheDocument();
    expect(screen.getByText("Redirects to foo.com")).toBeInTheDocument();
  });

  // w4/142: a pending claim was never routed and never got a certificate, so
  // its delete must not warn about removing either.
  it("says deleting a pending domain removes only the unverified claim", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for api.example.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This removes the pending claim for api.example.com. It was never verified, so nothing was served on it and no certificate was issued.",
    );
    expect(dialog).not.toHaveTextContent(/Ingress|expire/);
  });

  it("says deleting a pending auto-pair removes both unverified claims", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for foo.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This removes the pending claims for foo.com and www.foo.com.",
    );
  });

  // w4/539: deleting only the pending generated sibling keeps the canonical,
  // as ADR005 specifies, so the copy must not claim both go.
  it("says deleting a pending generated sibling removes only it", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for www.foo.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This removes only the pending claim for www.foo.com. foo.com stays as the canonical domain.",
    );
    expect(dialog).not.toHaveTextContent("pending claims for");
  });

  it("deletes a domain after confirming from the row menu", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for www.example.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(
      within(dialog).getByText("Delete www.example.com?"),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent("The service stops serving this domain.");
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(mockDeleteDomain).toHaveBeenCalledWith(
        "www.example.com",
        undefined,
      ),
    );
  });

  it("names both removals when deleting an auto-pair canonical domain", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([verifiedPair(apexDomain), verifiedPair(wwwSiblingDomain)]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for foo.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This removes foo.com and its automatically added redirect www.foo.com.",
    );
    await user.click(within(dialog).getByRole("button", { name: "Delete" }));

    await waitFor(() =>
      expect(mockDeleteDomain).toHaveBeenCalledWith("foo.com", "www.foo.com"),
    );
  });

  it("discloses the unchanged canonical when deleting only the generated redirect", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([verifiedPair(apexDomain), verifiedPair(wwwSiblingDomain)]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for www.foo.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent(
      "This removes only www.foo.com. foo.com remains the canonical domain and does not redirect.",
    );
  });

  it("treats explicitly claimed www and apex domains as independent", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        verifiedPair(apexDomain),
        verifiedPair({ ...wwwSiblingDomain, redirectForName: null }),
      ]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for foo.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    const dialog = await screen.findByRole("alertdialog");
    expect(dialog).toHaveTextContent("The service stops serving this domain.");
    expect(dialog).not.toHaveTextContent("automatically added redirect");
  });
  // w3/m85: a stalled certificate explains itself. Before this, a tenant whose
  // proxied apex failed the HTTP-01 challenge saw only a clock icon — the
  // blockeden.xyz case that sat "Pending" for 25 days (w3/037).
  it("shows cert-manager's reason and the fix-it hint on a blocked certificate", () => {
    const reason =
      "Waiting for HTTP-01 challenge propagation: wrong status code '404'";
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...verifiedDomain,
          name: "blockeden.xyz",
          domainType: "apex",
          certificateVerified: false,
          active: false,
          certificateReason: reason,
        },
      ]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getByText(reason, { exact: false })).toBeInTheDocument();
    expect(screen.getByText(/must be DNS-only/)).toBeInTheDocument();
  });

  it("leaves a pending domain with no reason exactly as before", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.queryByText(/Certificate blocked/)).not.toBeInTheDocument();
    expect(screen.queryByText(/must be DNS-only/)).not.toBeInTheDocument();
  });

  it("shows no certificate hint once the certificate is issued", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.queryByText(/Certificate blocked/)).not.toBeInTheDocument();
    expect(screen.queryByText(/must be DNS-only/)).not.toBeInTheDocument();
  });

  // w22/m831: conflicting AAAA or extra A records surface an accessible
  // inline conflict hint on unverified rows and clear once verified.
  it("shows the DNS verification conflict hint on an unverified row and clears it once verified", () => {
    const reason =
      "Conflicting AAAA DNS records detected. Remove AAAA records for this domain at your DNS provider so traffic and TLS verification route over IPv4.";
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...apexDomain,
          verificationReason: reason,
        },
      ]),
    );
    const { rerender } = render(<CustomDomainsSection serviceId="web" />);

    const alert = screen.getByRole("alert");
    expect(alert).toHaveTextContent("DNS conflict:");
    expect(alert).toHaveTextContent(reason);

    // Once DNS verifies (even if a stale string were passed), the conflict hint disappears.
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...verifiedPair(apexDomain),
          verificationReason: null,
        },
      ]),
    );
    rerender(<CustomDomainsSection serviceId="web" />);
    expect(screen.queryByText(/DNS conflict:/)).not.toBeInTheDocument();
    expect(screen.queryByText(reason)).not.toBeInTheDocument();
  });

  it("renders verificationReason as plain text without interpreting HTML", () => {
    const hostile = "<img src=x onerror=alert(1)> AAAA conflict";
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        {
          ...pendingDomain,
          verificationReason: hostile,
        },
      ]),
    );
    const { container } = render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getByRole("alert")).toHaveTextContent(hostile);
    expect(container.querySelector("img")).toBeNull();
  });

  it("omits the DNS conflict hint on ordinary unpointed pending domains", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.queryByText(/DNS conflict:/)).not.toBeInTheDocument();
  });
});

// Render's role table gives a Contributor no "Modify service configuration":
// adding, verifying and deleting a custom domain are can_create (w9/m619).
describe("CustomDomainsSection role gating (w9/m619)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("holds add, re-check and delete for a contributor", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "CONTRIBUTOR", canCreate: false }),
    );
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const add = screen.getByRole("button", { name: "Add Custom Domain" });
    expect(add).toBeDisabled();
    // The held button sits in the reason's tooltip trigger.
    expect(add.closest('[data-slot="tooltip-trigger"]')).not.toBeNull();
    await user.hover(add.closest('[data-slot="tooltip-trigger"]')!);
    expect((await screen.findAllByText(CREATE_REASON)).length).toBeGreaterThan(
      0,
    );

    expect(
      screen.getByRole("button", { name: "Re-check api.example.com" }),
    ).toBeDisabled();

    await user.click(
      screen.getByRole("button", { name: "Actions for api.example.com" }),
    );
    const remove = await screen.findByRole("menuitem", { name: "Delete" });
    expect(remove).toHaveAttribute("aria-disabled", "true");
    await user.click(remove);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    expect(mockAddDomain).not.toHaveBeenCalled();
    expect(mockVerifyDomain).not.toHaveBeenCalled();
    expect(mockDeleteDomain).not.toHaveBeenCalled();
  });

  it("leaves add, re-check and delete enabled for a developer", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManage: false }),
    );
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const add = screen.getByRole("button", { name: "Add Custom Domain" });
    expect(add).toBeEnabled();
    expect(add.closest('[data-slot="tooltip-trigger"]')).toBeNull();
    expect(
      screen.getByRole("button", { name: "Re-check api.example.com" }),
    ).toBeEnabled();
    await user.click(
      screen.getByRole("button", { name: "Actions for api.example.com" }),
    );
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }));
    expect(await screen.findByRole("alertdialog")).toBeInTheDocument();
  });
});

// w4/m967: Render's usage line, help popover, Additional Charges and the
// eligibility message, from owner(ownerId) and customDomainCountsByService.
describe("CustomDomainsSection plan allowance and eligibility (w4/m967)", () => {
  const priced = { used: 3, limit: 2, monthlyCostUsd: "0.175" };
  const held = { used: 3, limit: 2, monthlyCostUsd: null };

  function owner(over: {
    refusal?: CustomDomainCreateEligibilityReason | null;
    limitReached?: {
      used: number;
      limit: number;
      monthlyCostUsd: string | null;
    } | null;
  }) {
    mockUseCustomDomainOwner.mockReturnValue({
      refusal: null,
      limitReached: null,
      refetch: vi.fn(),
      ...over,
    });
  }

  function renderInWorkspace(plan = "hobby") {
    const workspace = { id: "tea-a", name: "Acme", plan } as WorkspaceView;
    return render(
      <WorkspaceContext.Provider
        value={{
          workspaces: [workspace],
          currentWorkspaceId: "tea-a",
          currentWorkspace: workspace,
          setCurrentWorkspaceId: () => undefined,
          loading: false,
          error: undefined,
          refetch: async () => undefined,
        }}
      >
        <CustomDomainsSection serviceId="web" ownerId="tea-a" />
      </WorkspaceContext.Provider>,
    );
  }

  /** The element whose own text, children included, reads exactly text. */
  const sentence = (text: string) =>
    screen.getByText(
      (_, el) =>
        el?.tagName === "P" &&
        el.textContent?.replace(/\s+/g, " ").trim() === text,
    );

  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("asks the workspace's owner reads with the service's ownerId", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(mockUseCustomDomainOwner).toHaveBeenCalledWith("tea-a");
  });

  it("shows no usage line below the plan's limit", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(screen.queryByText(/You have used/)).not.toBeInTheDocument();
  });

  it("states the extra domains and their price while the meter is live", () => {
    owner({ limitReached: priced });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(
      sentence(
        "You have used 2 / 2 custom domains included with your workspace plan, plus 1 more at $0.175 per month each.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "custom domains" }),
    ).toHaveAttribute("href", CUSTOM_DOMAINS_DOCS_URL);
  });

  it("shows the count without a price while the meter is held", () => {
    owner({ limitReached: held });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(
      sentence(
        "You have used 2 / 2 custom domains included with your workspace plan, plus 1 more.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/\$/)).not.toBeInTheDocument();
  });

  it("says only the included count at exactly the limit", () => {
    owner({ limitReached: { used: 2, limit: 2, monthlyCostUsd: "0.175" } });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(
      sentence(
        "You have used 2 / 2 custom domains included with your workspace plan.",
      ),
    ).toBeInTheDocument();
  });

  it("lists the services with domains, the price and the upgrade in the help popover", async () => {
    owner({ limitReached: priced });
    mockUseCustomDomainCounts.mockReturnValue({
      services: [
        { id: "srv-1", name: "web", count: 2 },
        { id: "srv-2", name: "docs", count: 1 },
      ],
      hasMore: true,
    });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace("hobby");
    await user.click(
      screen.getByRole("button", { name: "About custom domain usage" }),
    );
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(
      within(popover).getByText("The following services have custom domains:"),
    ).toBeInTheDocument();
    expect(within(popover).getByRole("link", { name: "web" })).toHaveAttribute(
      "href",
      "/services/srv-1",
    );
    expect(within(popover).getByText("(2 domains)")).toBeInTheDocument();
    expect(within(popover).getByText("(1 domain)")).toBeInTheDocument();
    expect(within(popover).getByText("and more services")).toBeInTheDocument();
    expect(popover).toHaveTextContent(
      "Additional custom domains are $0.175 per month.",
    );
    expect(
      within(popover).getByText(
        "Upgrade your workspace plan for more included domains.",
      ),
    ).toBeInTheDocument();
    expect(mockUseCustomDomainCounts).toHaveBeenCalledWith("tea-a");
  });

  it("leaves the upgrade line out on Scale", async () => {
    owner({ limitReached: priced });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace("scale");
    await user.click(
      screen.getByRole("button", { name: "About custom domain usage" }),
    );
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(popover).not.toHaveTextContent("Upgrade your workspace plan");
  });

  it("shows the Additional Charges in the Add dialog while the meter is live", async () => {
    owner({ limitReached: priced });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace();
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText("Additional Charges")).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "You have used 2 / 2 custom domains included with your workspace plan. Adding this domain will cost $0.175 per month.",
    );
  });

  it("shows no charge in the Add dialog while the meter is held", async () => {
    owner({ limitReached: held });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace();
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).queryByText("Additional Charges")).toBeNull();
    expect(dialog).not.toHaveTextContent("$");
  });

  it("swaps the Add dialog for the payment-method popover past the allowance", async () => {
    owner({
      refusal: CustomDomainCreateEligibilityReason.PaymentMethodRequired,
      limitReached: priced,
    });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace();
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(
      within(popover).getByText(
        "To add more custom domains, first add a card to your workspace.",
      ),
    ).toBeInTheDocument();
    expect(
      within(popover).getByRole("link", { name: "Add Card" }),
    ).toHaveAttribute("href", "/billing");
    expect(screen.queryByLabelText("Domain name")).not.toBeInTheDocument();
    expect(mockAddDomain).not.toHaveBeenCalled();
  });

  it("asks a member without billing access to ask an admin, with no billing button", async () => {
    vi.mocked(useCapabilities).mockReturnValue(
      mockCapabilities({ role: "DEVELOPER", canManageBilling: false }),
    );
    owner({
      refusal: CustomDomainCreateEligibilityReason.BillingBlocked,
      limitReached: priced,
    });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace();
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(
      within(popover).getByText(
        "Your workspace can't be billed for more custom domains right now. Ask a workspace admin to check its billing settings.",
      ),
    ).toBeInTheDocument();
    expect(
      within(popover).queryByRole("link", { name: "View Billing" }),
    ).toBeNull();
  });

  it("replaces the Add button with the refusal and the Billing link below the limit", () => {
    owner({ refusal: CustomDomainCreateEligibilityReason.BillingBlocked });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    expect(
      screen.queryByRole("button", { name: "Add Custom Domain" }),
    ).not.toBeInTheDocument();
    const refusal = screen.getByRole("status");
    expect(refusal).toHaveTextContent(
      "Your workspace can't be billed for more custom domains right now.",
    );
    expect(
      within(refusal).getByRole("link", { name: "Open Billing" }),
    ).toHaveAttribute("href", "/billing");
  });
});

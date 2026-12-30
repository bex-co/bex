import {
  describe,
  it,
  expect,
  vi,
  afterEach,
  beforeEach,
  beforeAll,
} from "vitest";
import { SUPPORT_CONTACT_URL } from "@/common/lib/support";
import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import i18n, { switchLanguage } from "@/i18n/init";
import { SUPPORTED_LANGUAGES } from "@/i18n";
import type { CustomDomainView } from "@/features/services/types";
import type {
  AddDomainError,
  AddedDomain,
} from "@/features/services/hooks/use-custom-domains";
import { PlainLink } from "@/test/mocks/router-link";
import { press } from "@/test/press";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { CREATE_REASON, mockCapabilities } from "@/test/mocks/capabilities";
import { CustomDomainCreateEligibilityReason } from "@/graphql/definitions";
import { WorkspaceContext } from "@/features/workspaces/context/context";
import type { WorkspaceView } from "@/features/workspaces/types";
import {
  CUSTOM_DOMAINS_DOCS_URL,
  DOMAIN_DOCS_PAIRING_ANCHOR,
} from "@/features/services/components/custom-domain-allowance";

// Drive the section by mocking the feature hooks — the same pattern as the
// env-vars panel test. The query hook is a vi.fn so each test picks the data;
// the mutation hook returns spies we assert on.
const mockUseCustomDomains = vi.fn();
const mockAddDomain = vi.fn();
const mockDeleteDomain = vi.fn();
const mockVerifyDomain = vi.fn();
const mockClearAddError = vi.fn();
let mockAddError: AddDomainError | null = null;
let mockBusy = false;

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
        busy: mockBusy,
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
  };
}

const wwwSiblingDomain: CustomDomainView = {
  name: "www.foo.com",
  domainType: "subdomain",
  dnsVerified: false,
  verificationReason: null,
  certificateVerified: false,
  redirectForName: "foo.com",
  certificateReason: null,
  dnsRecord: { type: "CNAME", name: "www", value: "web.onbex.co" },
};

// What bex-api says about a domain with a leftover AAAA record (w22/m831)
// and one whose CAA records refuse bex's certificate authorities (w21/m618).
const AAAA_CONFLICT =
  "Conflicting AAAA DNS records detected. Remove AAAA records for this domain at your DNS provider so traffic and TLS verification route over IPv4.";
const CAA_REFUSAL =
  'The domain\'s CAA records do not allow bex\'s certificate authorities to issue its certificate. Add CAA "issue" records for letsencrypt.org and pki.goog (and "issuewild" records for a wildcard domain), or remove the CAA records.';

type User = ReturnType<typeof userEvent.setup>;

/** Opens a row's DNS details from its menu (Render's "View DNS details"). */
async function openDnsDetails(user: User, name: string) {
  await user.click(screen.getByRole("button", { name: `Actions for ${name}` }));
  await user.click(
    await screen.findByRole("menuitem", { name: "View DNS details" }),
  );
  return screen.findByRole("dialog");
}

/** Opens a row's removal from its menu. */
async function openRemoval(user: User, name: string) {
  await user.click(screen.getByRole("button", { name: `Actions for ${name}` }));
  await user.click(
    await screen.findByRole("menuitem", { name: "Remove domain" }),
  );
  return screen.findByRole("alertdialog");
}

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
  mockBusy = false;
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
  // w4/m989: Render shows a service with no domains its Add button alone.
  it("shows only the Add button when there are no domains", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    render(<CustomDomainsSection serviceId="web" />);
    expect(
      screen.getByRole("button", { name: "Add Custom Domain" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(screen.queryByText("No custom domains")).toBeNull();
  });

  // w1/288: a placeholder here pushed every section below it down and back up
  // on a service with no domains.
  it("holds the empty card's shape until the first read brings a list", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const empty = render(<CustomDomainsSection serviceId="web" />);
    const emptyCard = empty.container.innerHTML;
    empty.unmount();

    mockUseCustomDomains.mockReturnValue(domainsResult([], { loading: true }));
    const { container, rerender } = render(
      <CustomDomainsSection serviceId="web" />,
    );
    expect(container.innerHTML).toBe(emptyCard);

    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    rerender(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByRole("table")).toBeInTheDocument();
  });

  // w4/849: Render's Add button sits under the list, above the usage line,
  // and the header holds only the title and description.
  it("puts the Add button after the title when there are no domains", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    render(<CustomDomainsSection serviceId="web" />);
    const add = screen.getByRole("button", { name: "Add Custom Domain" });
    const title = screen.getByText("Custom Domains");
    expect(
      Boolean(
        title.compareDocumentPosition(add) & Node.DOCUMENT_POSITION_FOLLOWING,
      ),
    ).toBe(true);
    expect(add.closest("[data-slot=card-action]")).toBeNull();
  });

  it("lists domains with an external link and both statuses", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    render(<CustomDomainsSection serviceId="web" />);

    const link = screen.getByRole("link", { name: /www\.example\.com/ });
    expect(link).toHaveAttribute("href", "https://www.example.com");
    expect(screen.getByText("Verified")).toBeInTheDocument();
    expect(screen.getByText("Certificate Issued")).toBeInTheDocument();
  });

  // Render's words (its dashboard bundle, w4/m968): a domain that waits says
  // so, and one whose DNS or certificate failed says that instead of
  // "Pending".
  it.each([
    [
      "an unpointed domain",
      pendingDomain,
      "Waiting for DNS",
      "Waiting for Verification",
    ],
    [
      "a domain with a leftover AAAA record",
      { ...pendingDomain, verificationReason: AAAA_CONFLICT },
      "Verification Error",
      "Waiting for Verification",
    ],
    [
      "a verified domain issuing its certificate",
      { ...verifiedDomain, certificateVerified: false },
      "Verified",
      "Certificate Pending",
    ],
    [
      "a verified domain whose certificate cert-manager is still issuing",
      {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: "Issuing certificate as Secret does not exist",
      },
      "Verified",
      "Certificate Pending",
    ],
    [
      "a verified domain whose CAA record refuses the issuer",
      {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: CAA_REFUSAL,
      },
      "Verified",
      "Certificate Error",
    ],
    [
      "a domain with an issued certificate",
      verifiedDomain,
      "Verified",
      "Certificate Issued",
    ],
  ])("names %s in Render's words", (_, domain, dns, certificate) => {
    mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
    render(<CustomDomainsSection serviceId="web" />);
    const [, row] = screen.getAllByRole("row");
    const cells = within(row).getAllByRole("cell");
    expect(cells[1]).toHaveTextContent(dns);
    expect(cells[2]).toHaveTextContent(certificate);
  });

  // The reason bex-api gives (w22/m831's conflicting record, w3/m85's
  // cert-manager text) is the status's tooltip, as plain text.
  it.each([
    [
      "Verification Error",
      { ...pendingDomain, verificationReason: AAAA_CONFLICT },
      AAAA_CONFLICT,
    ],
    [
      "Certificate Error",
      {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: CAA_REFUSAL,
      },
      CAA_REFUSAL,
    ],
  ])("says why in the %s badge's tooltip", async (status, domain, reason) => {
    mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.queryByText(reason)).not.toBeInTheDocument();

    const badge = screen.getByText(status);
    expect(badge).toHaveAttribute("tabindex", "0");
    await user.hover(badge);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(reason);
  });

  it("puts a reason in the tooltip as text, never as HTML", async () => {
    const hostile = "<img src=x onerror=alert(1)> AAAA conflict";
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...pendingDomain, verificationReason: hostile }]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    await user.hover(screen.getByText("Verification Error"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent(hostile);
    expect(document.querySelector("img")).toBeNull();
  });

  it("gives a status with no reason no tooltip and no tab stop", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByText("Waiting for DNS")).not.toHaveAttribute("tabindex");
  });

  it("shows Render's sentence when the list cannot be read", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([], { error: new Error("boom") }),
    );
    render(<CustomDomainsSection serviceId="web" />);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "We're sorry, we weren't able to load custom domains for this service. Please refresh to try again.",
    );
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("opens the add dialog and submits a valid FQDN", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Domain name"),
      "shop.example.com",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    await waitFor(() =>
      expect(mockAddDomain).toHaveBeenCalledWith("shop.example.com"),
    );
  });

  // w3-routine/344: Enter sent the domain again while it was being added.
  it("adds the domain once by Enter, and nothing while it is being added", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    mockAddDomain.mockReturnValue(new Promise(() => {}));
    const user = userEvent.setup();
    const { rerender } = render(<CustomDomainsSection serviceId="web" />);
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const name = await screen.findByLabelText("Domain name");
    await user.type(name, "shop.example.com{Enter}");
    expect(mockAddDomain).toHaveBeenCalledExactlyOnceWith("shop.example.com");

    mockBusy = true;
    rerender(<CustomDomainsSection serviceId="web" />);
    await user.type(name, "{Enter}");
    expect(mockAddDomain).toHaveBeenCalledOnce();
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
    expect(within(dialog).getByLabelText("Domain name")).toBeInTheDocument();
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
    await user.type(within(dialog).getByLabelText("Domain name"), "a");
    expect(mockClearAddError).toHaveBeenCalled();
  });

  it("rejects a malformed hostname without calling the mutation", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(
      within(dialog).getByLabelText("Domain name"),
      "not a domain",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(within(dialog).getByRole("alert")).toHaveTextContent(
      "Must be a valid domain name",
    );
    expect(within(dialog).getByLabelText("Domain name")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(mockAddDomain).not.toHaveBeenCalled();
  });

  it("says Required for an empty name without calling the mutation", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const dialog = await screen.findByRole("dialog");
    await user.type(within(dialog).getByLabelText("Domain name"), "   ");
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(within(dialog).getByRole("alert")).toHaveTextContent(/^Required$/);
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
    await user.type(within(dialog).getByLabelText("Domain name"), typed);
    await user.click(
      within(dialog).getByRole("button", { name: "Add Domain" }),
    );

    expect(screen.queryByText("Must be a valid domain name")).toBeNull();
    expect(mockAddDomain).toHaveBeenCalledWith(sent);
  });

  // The DNS details (Render's "View DNS details") carry the records to
  // create, as the per-row panel did before w4/m968.
  // w4/m326: a wildcard needs Render's two records, the CNAME at * and the
  // _acme-challenge delegation its certificate is issued through.
  it("shows a wildcard's two records", async () => {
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
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "*.example.com");

    expect(within(dialog).getAllByText("CNAME")).toHaveLength(2);
    expect(within(dialog).getByText("*")).toBeInTheDocument();
    expect(within(dialog).getByText("_acme-challenge")).toBeInTheDocument();
    expect(within(dialog).getByText("web.verify.onbex.co")).toBeInTheDocument();
    expect(
      within(dialog).getByText(/A wildcard domain also needs this record/),
    ).toBeInTheDocument();
    // Each copy button names its record (w4/482).
    expect(
      within(dialog).getByRole("button", {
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

  it("shows exactly one traffic record for an unverified domain — no TXT step", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    // No record shows in the table itself, as on Render.
    expect(screen.queryByText("web.onbex.co")).not.toBeInTheDocument();
    const dialog = await openDnsDetails(user, "api.example.com");

    expect(within(dialog).getByText("CNAME")).toBeInTheDocument();
    // The Host is zone-relative (w4/092) — never an FQDN beside a label.
    expect(within(dialog).getByText("api")).toBeInTheDocument();
    expect(
      within(dialog).getByText(/in the example\.com zone/),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("web.onbex.co")).toBeInTheDocument();
    // Render parity (w5/m137): no ownership TXT anywhere in the details.
    expect(dialog.textContent).not.toContain("TXT");
    expect(dialog.textContent).not.toContain("_bex-challenge");
    expect(dialog.textContent).not.toContain("bex-domain-verification");
    // Verb-shaped, type-discriminated copy names (m101/t014) — not bare "Host"/"Target".
    expect(
      within(dialog).getByRole("button", {
        name: "Copy CNAME host for api.example.com",
      }),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", {
        name: "Copy CNAME target for api.example.com",
      }),
    ).toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", { name: "Host" }),
    ).not.toBeInTheDocument();
    expect(
      within(dialog).queryByRole("button", { name: "Target" }),
    ).not.toBeInTheDocument();
  });

  // w6/237: Render's DNS guides tell tenants to remove existing AAAA records
  // for every domain kind (subdomain, apex, wildcard), and the post-add dialog
  // shares DnsRecordFields with the DNS details.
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
    async (_, domain) => {
      mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
      const user = userEvent.setup();
      render(<CustomDomainsSection serviceId="web" />);
      const dialog = await openDnsDetails(user, domain.name);
      expect(
        within(dialog).getByText(/Remove any existing AAAA \(IPv6\) records/),
      ).toBeInTheDocument();
    },
  );

  // w21/m618: the CAA values both of bex's CAs need, as Render's
  // custom-domains page and the bex-domains CLI skill give them.
  it("names the CAA values for both certificate authorities", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "api.example.com");
    const hint = within(dialog).getByText(/If your domain has CAA records/);
    expect(hint).toHaveTextContent("letsencrypt.org");
    expect(hint).toHaveTextContent("pki.goog");
    expect(hint).toHaveTextContent("issuewild");
  });

  it("shows apex guidance for an apex domain", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...apexDomain, name: "example.com" }]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "example.com");
    expect(within(dialog).getByText("ALIAS")).toBeInTheDocument();
    expect(
      within(dialog).getByText(/Apex domains can't use a plain CNAME/),
    ).toBeInTheDocument();
    expect(
      within(dialog).getByText(/in the example\.com zone/),
    ).toBeInTheDocument();
    expect(dialog.textContent).not.toContain("_bex-challenge");
  });

  it("shows the committed edge address as the apex's A record, with no change warning (w4/740)", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        { ...apexDomain, name: "example.com", edgeAddresses: ["203.0.113.10"] },
      ]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "example.com");
    expect(
      within(dialog).getByText(
        "No ALIAS/ANAME or CNAME flattening? Create this A record for @ instead. It points your root domain to bex's load balancer IP.",
      ),
    ).toBeInTheDocument();
    expect(within(dialog).getByText("203.0.113.10")).toBeInTheDocument();
    expect(within(dialog).getAllByText("A")).toHaveLength(1);
    // Render's 216.24.57.1 is a committed address, and so is bex's: nothing
    // tells the tenant it can change or to resolve the target themselves.
    expect(dialog.textContent).not.toMatch(/can change|resolves to/);
  });

  it("shows no A record for an apex when no edge address is committed (w4/740)", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...apexDomain, edgeAddresses: [] }]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "foo.com");
    expect(within(dialog).getByText("ALIAS")).toBeInTheDocument();
    expect(within(dialog).queryByText("A")).not.toBeInTheDocument();
    expect(
      within(dialog).queryByText(/No ALIAS\/ANAME or CNAME flattening/),
    ).not.toBeInTheDocument();
  });

  it("names every DNS copy button by its domain and edge address (w4/482)", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([{ ...apexDomain, edgeAddresses: ["203.0.113.10"] }]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "foo.com");
    const names = within(dialog)
      .getAllByRole("button", { name: /^Copy .* (host|target) for / })
      .map((b) => b.getAttribute("aria-label") ?? b.textContent ?? "");
    // ALIAS + the A row, each with a host and a target button.
    expect(names).toHaveLength(4);
    expect(new Set(names).size).toBe(names.length);
    expect(names).toContain("Copy A target for foo.com (203.0.113.10)");
    expect(names).toContain("Copy ALIAS host for foo.com");
  });

  // w4/m989: Render's Add is two steps. The second is the new domain's DNS
  // details, read from the list the add refreshed.
  function listAfterAdd(added: AddedDomain, listed: CustomDomainView[]) {
    let list: CustomDomainView[] = [];
    mockUseCustomDomains.mockImplementation(() => domainsResult(list));
    mockAddDomain.mockImplementation(async () => {
      list = listed;
      return added;
    });
  }

  /** Adds `typed` from the Add dialog and returns the dialog left open. */
  async function addFromDialog(user: User, typed: string) {
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const add = await screen.findByRole("dialog");
    await user.type(within(add).getByLabelText("Domain name"), typed);
    await user.click(within(add).getByRole("button", { name: "Add Domain" }));
    await waitFor(() => expect(add).not.toBeInTheDocument());
    return screen.findByRole("dialog");
  }

  /** The dialog's stepper: each step's text and whether it is current. */
  function steps(dialog: HTMLElement) {
    return within(
      within(dialog).getByRole("list", { name: "Domain setup progress" }),
    )
      .getAllByRole("listitem")
      .map((step) => [
        step.textContent?.replace(/^\d/, ""),
        step.getAttribute("aria-current"),
      ]);
  }

  it("opens on Render's first step, Choose domain name", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const add = await screen.findByRole("dialog");
    expect(
      within(add).getByRole("heading", { name: "Add Custom Domain" }),
    ).toBeInTheDocument();
    expect(add).toHaveAccessibleDescription(
      "Verify a new domain for your service.",
    );
    expect(steps(add)).toEqual([
      ["Choose domain name", "step"],
      ["Add DNS records", null],
    ]);
    expect(within(add).getByLabelText("Domain name")).toHaveAttribute(
      "placeholder",
      "www.example.com",
    );
  });

  it("previews the redirect an apex or www name will create before submit", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const add = await screen.findByRole("dialog");
    const field = within(add).getByLabelText("Domain name");
    const preview = within(add).getByRole("status");

    await user.type(field, "www.example.com");
    await waitFor(() =>
      expect(preview).toHaveTextContent(
        /^bex will redirect example\.com to www\.example\.com$/,
      ),
    );
    expect(
      within(preview).getByRole("link", { name: "redirect" }),
    ).toHaveAttribute(
      "href",
      `${CUSTOM_DOMAINS_DOCS_URL}#${DOMAIN_DOCS_PAIRING_ANCHOR}`,
    );
    expect(DOMAIN_DOCS_PAIRING_ANCHOR).toBe(
      "1-add-your-domain-in-the-render-dashboard",
    );

    await user.clear(field);
    await user.type(field, "example.com");
    await waitFor(() =>
      expect(preview).toHaveTextContent(
        /^bex will redirect www\.example\.com to example\.com$/,
      ),
    );

    for (const unpaired of ["api.example.com", "*.example.com"]) {
      await user.clear(field);
      await user.type(field, unpaired);
      await waitFor(() => expect(preview).toBeEmptyDOMElement());
    }
    expect(mockAddDomain).not.toHaveBeenCalled();
  });

  it("goes on to the new domain's DNS details, Render's second step", async () => {
    listAfterAdd({ primary: pendingDomain, sibling: null }, [pendingDomain]);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await addFromDialog(user, "api.example.com");

    expect(mockAddDomain).toHaveBeenCalledWith("api.example.com");
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    expect(
      within(details).getByRole("heading", { name: "Add Custom Domain" }),
    ).toBeInTheDocument();
    expect(steps(details)).toEqual([
      ["Choose domain name (Completed)", null],
      ["Add DNS records", "step"],
    ]);
    expect(within(details).getByText("web.onbex.co")).toBeInTheDocument();
    expect(
      within(details).getByText(/Remove any existing AAAA \(IPv6\) records/),
    ).toBeInTheDocument();
    expect(details.textContent).not.toContain("_bex-challenge");
    expect(details.textContent).not.toContain("TXT");
    expect(details).toHaveTextContent(
      "You can return to this page at any time to complete the verification process.",
    );
    expect(
      within(details).getAllByRole("button", { name: "Close" }).length,
    ).toBeGreaterThan(0);
    expect(
      within(details).getByRole("button", { name: "Verify" }),
    ).toBeEnabled();
    expect(within(details).queryByRole("button", { name: "Done" })).toBeNull();
  });

  it("verifies on the DNS step with the row's check and reports it there", async () => {
    listAfterAdd({ primary: pendingDomain, sibling: null }, [pendingDomain]);
    mockVerifyDomain.mockResolvedValue(pendingDomain);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await addFromDialog(user, "api.example.com");
    await user.click(within(details).getByRole("button", { name: "Verify" }));

    await waitFor(() =>
      expect(details).toHaveTextContent(
        "We weren't able to verify api.example.com",
      ),
    );
    expect(mockVerifyDomain).toHaveBeenCalledWith(pendingDomain);
    expect(
      within(details).getByRole("button", { name: "Retry Verification" }),
    ).toBeInTheDocument();
    // The row, under the modal, reads the failed check too.
    expect(
      screen.getByRole("button", {
        name: "Retry Verification (api.example.com)",
        hidden: true,
      }),
    ).toBeInTheDocument();
  });

  it("keeps the Add dialog open when the add fails", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([]));
    mockAddDomain.mockResolvedValue(null);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const add = await screen.findByRole("dialog");
    await user.type(
      within(add).getByLabelText("Domain name"),
      "api.example.com",
    );
    await user.click(within(add).getByRole("button", { name: "Add Domain" }));

    await waitFor(() => expect(mockAddDomain).toHaveBeenCalled());
    expect(add).toBeInTheDocument();
    expect(steps(add)[0]).toEqual(["Choose domain name", "step"]);
  });

  it("lists both records of an added pair with Render's line (w6/m23)", async () => {
    listAfterAdd({ primary: apexDomain, sibling: wwwSiblingDomain }, [
      apexDomain,
      wwwSiblingDomain,
    ]);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await addFromDialog(user, "foo.com");

    expect(details).toHaveTextContent(
      "To verify your root domain and www subdomain, we need you to add these two DNS records.",
    );
    // www first, then the apex, as Render lists them.
    const halves = within(details).getAllByRole("heading", { level: 3 });
    expect(halves.map((h) => h.textContent?.replace(/^\d/, ""))).toEqual([
      "www.foo.com",
      "foo.com",
    ]);
    expect(
      within(halves[0].closest("li")!).getByRole("button", {
        name: "Copy CNAME host for www.foo.com",
      }),
    ).toBeInTheDocument();
    expect(
      within(halves[1].closest("li")!).getByRole("button", {
        name: "Copy ALIAS host for foo.com",
      }),
    ).toBeInTheDocument();
    // What every record needs is said once.
    expect(
      within(details).getAllByText(/Remove any existing AAAA \(IPv6\) records/),
    ).toHaveLength(1);
  });

  it("lists both records from the redirecting half's DNS details", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await openDnsDetails(user, "www.foo.com");
    expect(
      within(details)
        .getAllByRole("heading", { level: 3 })
        .map((h) => h.textContent?.replace(/^\d/, "")),
    ).toEqual(["www.foo.com", "foo.com"]);
  });

  // Render's `apexOnly`: the redirecting apex of a www-canonical pair.
  it("lists a www-canonical pair from its www name, and the redirecting apex's own record", async () => {
    const wwwCanonical: CustomDomainView = {
      ...wwwSiblingDomain,
      redirectForName: null,
    };
    const redirectingApex: CustomDomainView = {
      ...apexDomain,
      redirectForName: "www.foo.com",
    };
    mockUseCustomDomains.mockReturnValue(
      domainsResult([redirectingApex, wwwCanonical]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const fromWww = await openDnsDetails(user, "www.foo.com");
    expect(within(fromWww).getAllByRole("heading", { level: 3 })).toHaveLength(
      2,
    );
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    const fromApex = await openDnsDetails(user, "foo.com");
    expect(within(fromApex).queryAllByRole("heading", { level: 3 })).toEqual(
      [],
    );
    expect(fromApex).not.toHaveTextContent("these two DNS records");
    expect(
      within(fromApex).getByRole("button", {
        name: "Copy ALIAS host for foo.com",
      }),
    ).toBeInTheDocument();
    expect(
      within(fromApex).queryByRole("button", {
        name: "Copy CNAME host for www.foo.com",
      }),
    ).toBeNull();
  });

  it("says a verified pair was verified with its two records, with no steps", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([verifiedPair(apexDomain), verifiedPair(wwwSiblingDomain)]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await openDnsDetails(user, "foo.com");
    expect(
      within(details).getByRole("heading", {
        name: "Custom Domain DNS Records",
      }),
    ).toBeInTheDocument();
    expect(details).toHaveTextContent(
      "We've verified your root domain and www subdomain using these two DNS records.",
    );
    expect(
      within(details).queryByRole("list", { name: "Domain setup progress" }),
    ).toBeNull();
  });

  it("checks both halves of a pair from its DNS details, the apex first", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    mockVerifyDomain.mockImplementation(async (domain) => domain);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await openDnsDetails(user, "www.foo.com");
    await user.click(within(details).getByRole("button", { name: "Verify" }));

    await waitFor(() => expect(mockVerifyDomain).toHaveBeenCalledTimes(2));
    expect(
      mockVerifyDomain.mock.calls.map(([d]) => (d as CustomDomainView).name),
    ).toEqual(["foo.com", "www.foo.com"]);
    await waitFor(() =>
      expect(details).toHaveTextContent(
        "We weren't able to verify www.foo.com",
      ),
    );
  });

  it("checks only the half a check can help, and closes once it verifies", async () => {
    const verifiedWww = verifiedPair(wwwSiblingDomain);
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, verifiedWww]),
    );
    mockVerifyDomain.mockResolvedValue({ ...apexDomain, dnsVerified: true });
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const details = await openDnsDetails(user, "foo.com");
    await user.click(within(details).getByRole("button", { name: "Verify" }));

    await waitFor(() => expect(details).not.toBeInTheDocument());
    expect(mockVerifyDomain).toHaveBeenCalledTimes(1);
    expect(mockVerifyDomain).toHaveBeenCalledWith(apexDomain);
  });

  // w3-routine/216: the DNS step is wide, and its record rows size Type,
  // Host and Target proportionally by @container, not equal viewport thirds.
  it("widens the DNS step to sm:max-w-2xl, and the Add dialog stays narrow (w3-routine/216)", async () => {
    const longTargetDomain: CustomDomainView = {
      ...pendingDomain,
      name: "qa-20261208-clip.example.com",
      dnsRecord: {
        type: "CNAME",
        name: "qa-20261208-clip",
        value: "qa-20261208-web.onbex.co",
      },
    };
    listAfterAdd({ primary: longTargetDomain, sibling: null }, [
      longTargetDomain,
    ]);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    expect(await screen.findByRole("dialog")).toHaveClass("sm:max-w-lg");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

    const details = await addFromDialog(user, "qa-20261208-clip.example.com");
    expect(details).toHaveClass("sm:max-w-2xl");
    expect(details).not.toHaveClass("sm:max-w-lg");

    const targetCode = within(details).getByText("qa-20261208-web.onbex.co");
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

    await user.click(
      within(details).getAllByRole("button", { name: "Close" })[0],
    );
    await user.click(screen.getByRole("button", { name: "Add Custom Domain" }));
    const reopened = await screen.findByRole("dialog");
    expect(reopened).toHaveClass("sm:max-w-lg");
    expect(within(reopened).getByLabelText("Domain name")).toHaveValue("");
  });

  it("uses @container proportional columns for CNAME, ALIAS/A, wildcard TXT and a pair's rows in the DNS details (w3-routine/216)", async () => {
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
      domainsResult([
        pendingDomain,
        apexWithFallback,
        wwwSiblingDomain,
        wildcardTxtDomain,
      ]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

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

    // Each domain's DNS details: CNAME, the pair's CNAME and ALIAS with the
    // A fallback, and wildcard TXT.
    for (const [name, targets] of [
      ["api.example.com", ["web.onbex.co"]],
      ["foo.com", ["web.onbex.co", "203.0.113.10"]],
      [
        "*.example.com",
        ["qa-20261208-web.onbex.co", "acme-validation-token-value-1234567890"],
      ],
    ] as const) {
      const details = await openDnsDetails(user, name);
      assertProportionalRows(details, [...targets]);
      await user.click(
        within(details).getAllByRole("button", { name: "Close" })[0],
      );
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );
    }
  });

  // Render shows Verify only where a check can help: an unverified domain
  // ("Verify"), or one whose verification or certificate failed ("Retry
  // Verification"). Its accessible name names the domain (w4/540).
  it.each([
    ["a domain with an issued certificate", verifiedDomain, null],
    [
      "a verified domain issuing its certificate",
      { ...verifiedDomain, certificateVerified: false },
      null,
    ],
    ["an unverified domain", pendingDomain, "Verify"],
    [
      "a domain with a conflicting record",
      { ...pendingDomain, verificationReason: AAAA_CONFLICT },
      "Retry Verification",
    ],
    [
      "a domain whose certificate failed",
      {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: CAA_REFUSAL,
      },
      "Retry Verification",
    ],
  ])("offers on %s: %s", async (_, domain, label) => {
    mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const control = screen.queryByRole("button", {
      name: new RegExp(`^(Verify|Retry Verification) \\(`),
    });
    if (label === null) {
      expect(control).toBeNull();
      return;
    }
    expect(control).toHaveAccessibleName(`${label} (${domain.name})`);
    await user.hover(control!);
    expect(await screen.findByRole("tooltip")).toHaveTextContent(label);
  });

  it("verifies a waiting domain from its row", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    mockVerifyDomain.mockResolvedValue({ ...pendingDomain, dnsVerified: true });
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    );
    await waitFor(() =>
      expect(mockVerifyDomain).toHaveBeenCalledWith(pendingDomain),
    );
    // Verified: nothing to show beyond the hook's "Verified <name>" toast.
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("says Verifying... while its check runs", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    let finish: (view: CustomDomainView | null) => void = () => undefined;
    mockVerifyDomain.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    await user.click(
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    );
    expect(
      await screen.findByRole("button", {
        name: "Verifying... (api.example.com)",
      }),
    ).toBeDisabled();
    await act(async () => finish(null));
    expect(
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    ).toBeEnabled();
  });

  // Render's flow: a check that leaves the domain unverified opens its DNS
  // details, with the AAAA and CAA instructions, and the row reads
  // "Verification Error" with "Retry Verification" from then on.
  it("opens the DNS details when a check leaves the domain unverified", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    mockVerifyDomain.mockResolvedValue(pendingDomain);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("heading", { name: "Add Custom Domain" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent("Verify a new domain for your service.");
    expect(dialog).toHaveTextContent(
      "We weren't able to verify api.example.com",
    );
    expect(dialog).toHaveTextContent(
      "Please check that your DNS records are correct and follow the special instructions for AAAA records and CAA records.",
    );
    // Render's anchors of its custom-domains page, and its support link (w4/848).
    for (const [name, href] of [
      [
        "AAAA records",
        `${CUSTOM_DOMAINS_DOCS_URL}#2-configure-dns-with-your-provider`,
      ],
      ["CAA records", `${CUSTOM_DOMAINS_DOCS_URL}#caa-records`],
      [
        "propagate",
        `${CUSTOM_DOMAINS_DOCS_URL}#speeding-up-domain-verification`,
      ],
      ["Read the docs", CUSTOM_DOMAINS_DOCS_URL],
      ["contact support", SUPPORT_CONTACT_URL],
    ]) {
      expect(within(dialog).getByRole("link", { name })).toHaveAttribute(
        "href",
        href,
      );
    }
    expect(dialog).toHaveTextContent(
      "DNS changes can take 24 hours or longer to propagate. If the problem persists, contact support for assistance.",
    );
    // The record to create is right there.
    expect(within(dialog).getByText("web.onbex.co")).toBeInTheDocument();
    expect(
      within(dialog).getByRole("button", { name: "Retry Verification" }),
    ).toBeEnabled();
    await user.click(
      within(dialog).getAllByRole("button", { name: "Close" })[0],
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(screen.getByText("Verification Error")).toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: "Retry Verification (api.example.com)",
      }),
    ).toBeInTheDocument();
  });

  it("opens nothing when the check itself failed", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    mockVerifyDomain.mockResolvedValue(null);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    );
    await waitFor(() => expect(mockVerifyDomain).toHaveBeenCalled());
    // The hook's warning toast says so; the row still waits for DNS.
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.getByText("Waiting for DNS")).toBeInTheDocument();
  });

  it("retries a failed certificate without opening the DNS details", async () => {
    const failed = {
      ...verifiedDomain,
      certificateVerified: false,
      certificateReason: CAA_REFUSAL,
    };
    mockUseCustomDomains.mockReturnValue(domainsResult([failed]));
    mockVerifyDomain.mockResolvedValue(failed);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", {
        name: "Retry Verification (www.example.com)",
      }),
    );
    await waitFor(() => expect(mockVerifyDomain).toHaveBeenCalledWith(failed));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  // The DNS details say where verification and the certificate stand, in
  // Render's words, and offer Verify only while a check can help.
  it("verifies from the DNS details and shows the failed check there", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([pendingDomain]));
    mockVerifyDomain.mockResolvedValue(pendingDomain);
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openDnsDetails(user, "api.example.com");

    expect(dialog).toHaveTextContent(
      "DNS changes can take 24 hours or longer to propagate.",
    );
    expect(dialog).toHaveTextContent(
      "You can return to this page at any time to complete the verification process.",
    );
    expect(dialog).not.toHaveTextContent("We weren't able to verify");
    await user.click(within(dialog).getByRole("button", { name: "Verify" }));

    await waitFor(() =>
      expect(dialog).toHaveTextContent(
        "We weren't able to verify api.example.com",
      ),
    );
    expect(mockVerifyDomain).toHaveBeenCalledWith(pendingDomain);
    expect(
      within(dialog).getByRole("button", { name: "Retry Verification" }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
  });

  it.each([
    [
      "issuing",
      { ...verifiedDomain, certificateVerified: false },
      "We're issuing a certificate for www.example.com",
      null,
    ],
    [
      "issued",
      verifiedDomain,
      "We've issued a certificate for www.example.com",
      null,
    ],
    [
      "failed",
      {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: CAA_REFUSAL,
      },
      "We weren't able to issue a certificate for www.example.com",
      "Retry Verification",
    ],
  ])(
    "says a verified domain's certificate is %s in its DNS details",
    async (_, domain, line, button) => {
      mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
      const user = userEvent.setup();
      render(<CustomDomainsSection serviceId="web" />);
      const dialog = await openDnsDetails(user, "www.example.com");

      expect(
        within(dialog).getByRole("heading", {
          name: "Custom Domain DNS Records",
        }),
      ).toBeInTheDocument();
      expect(dialog).toHaveTextContent("We've verified www.example.com");
      expect(dialog).toHaveTextContent(line);
      if (domain.certificateReason) {
        expect(dialog).toHaveTextContent(domain.certificateReason);
      }
      const verify = within(dialog).queryByRole("button", {
        name: /^(Verify|Retry Verification)$/,
      });
      if (button) expect(verify).toHaveAccessibleName(button);
      else expect(verify).toBeNull();
      // The footer's Close beside the corner's.
      expect(
        within(dialog).getAllByRole("button", { name: "Close" }),
      ).toHaveLength(2);
    },
  );

  it("tags the redirecting half beside its name and says nothing on the canonical row (w4/848)", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    expect(screen.getAllByText(/redirects/i)).toHaveLength(1);
    const tag = screen.getByText("redirects to foo.com");
    expect(tag).toHaveAttribute("data-slot", "badge");
    expect(
      tag.closest("td")?.querySelector("a[href='https://www.foo.com']"),
    ).not.toBeNull();
  });

  // w4/436: each row's controls name their own domain, so a screen-reader or
  // voice-control user can pick the domain to inspect or remove.
  it("names each row's actions menu and Verify control after its domain", () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([apexDomain, wwwSiblingDomain]),
    );
    render(<CustomDomainsSection serviceId="web" />);

    for (const name of ["foo.com", "www.foo.com"]) {
      expect(
        screen.getByRole("button", { name: `Actions for ${name}` }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: `Verify (${name})` }),
      ).toBeInTheDocument();
    }
  });

  // As on Render, the redirecting half of a www/apex pair has no Remove: it
  // goes with its canonical domain.
  it("offers no Remove on the redirecting half of a pair", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([verifiedPair(apexDomain), verifiedPair(wwwSiblingDomain)]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("button", { name: "Actions for www.foo.com" }),
    );
    const menu = await screen.findByRole("menu");
    expect(
      within(menu).getByRole("menuitem", { name: "View DNS details" }),
    ).toBeInTheDocument();
    expect(
      within(menu).queryByRole("menuitem", { name: "Remove domain" }),
    ).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    await user.click(
      screen.getByRole("button", { name: "Actions for foo.com" }),
    );
    expect(
      await screen.findByRole("menuitem", { name: "Remove domain" }),
    ).toBeInTheDocument();
  });

  // Render's "Remove Custom Domain": removal waits for the exact
  // `sudo remove <name>`, and the advice to remove the DNS records.
  it("removes a domain only after its typed sudo remove", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openRemoval(user, "www.example.com");

    expect(
      within(dialog).getByRole("heading", { name: "Remove Custom Domain" }),
    ).toBeInTheDocument();
    expect(dialog).toHaveTextContent(
      "bex will stop serving all requests for www.example.com.",
    );
    expect(dialog).toHaveTextContent(
      "Are you sure you want to remove this domain?",
    );
    expect(dialog).toHaveTextContent(
      "For security reasons, we recommend that you also remove any DNS records for this domain that point to bex.",
    );
    expect(dialog).toHaveTextContent(
      "Type sudo remove www.example.com below to confirm.",
    );
    const confirm = within(dialog).getByRole("button", {
      name: "Remove Custom Domain",
    });
    const field = within(dialog).getByLabelText("Sudo Command");
    expect(confirm).toBeDisabled();

    await user.type(field, "sudo remove example.com");
    expect(confirm).toBeDisabled();
    await user.click(confirm);
    expect(mockDeleteDomain).not.toHaveBeenCalled();

    await user.clear(field);
    await user.type(field, "sudo remove www.example.com");
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    await waitFor(() =>
      expect(mockDeleteDomain).toHaveBeenCalledWith(
        "www.example.com",
        undefined,
      ),
    );
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
  });

  it("starts the typed phrase over when the removal is reopened", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    let dialog = await openRemoval(user, "www.example.com");
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo remove www.example.com",
    );
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );

    dialog = await openRemoval(user, "www.example.com");
    expect(within(dialog).getByLabelText("Sudo Command")).toHaveValue("");
    expect(
      within(dialog).getByRole("button", { name: "Remove Custom Domain" }),
    ).toBeDisabled();
    expect(mockDeleteDomain).not.toHaveBeenCalled();
  });

  // Render's body follows the domain's state: still verifying, issuing its
  // certificate, or serving.
  it.each([
    [
      "an unverified domain",
      pendingDomain,
      [
        "Please contact support before removing this domain if you're waiting unexpectedly long for its verification.",
        "Verifying your DNS records may take 24 hours or longer. Removing and then re-adding the domain can delay this process.",
        "Are you sure you want to remove domain api.example.com?",
      ],
    ],
    [
      "a domain issuing its certificate",
      {
        ...pendingDomain,
        dnsVerified: true,
      },
      [
        "Please contact support before removing this domain if you're waiting unexpectedly long for its TLS certificate.",
        "Issuing your certificate might take an hour or longer. Removing and then re-adding the domain can delay this process.",
        "Are you sure you want to remove domain api.example.com?",
      ],
    ],
  ])("explains removing %s", async (_, domain, lines) => {
    mockUseCustomDomains.mockReturnValue(domainsResult([domain]));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openRemoval(user, "api.example.com");
    for (const line of lines) expect(dialog).toHaveTextContent(line);
    expect(dialog).not.toHaveTextContent("will stop serving");
    const support = within(dialog).queryByRole("link", {
      name: "contact support",
    });
    if (lines[0].includes("contact support")) {
      expect(support).toHaveAttribute("href", SUPPORT_CONTACT_URL);
    } else expect(support).toBeNull();
  });

  // bex-api removes a canonical domain's auto-added redirecting half with it
  // (ADR005 § www ↔ apex pairing), so the dialog says so.
  it("names the redirecting half that goes with a canonical domain", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([verifiedPair(apexDomain), verifiedPair(wwwSiblingDomain)]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = await openRemoval(user, "foo.com");

    expect(dialog).toHaveTextContent(
      "www.foo.com, which redirects to this domain, is removed with it.",
    );
    await user.type(
      within(dialog).getByLabelText("Sudo Command"),
      "sudo remove foo.com",
    );
    await user.click(
      within(dialog).getByRole("button", { name: "Remove Custom Domain" }),
    );
    await waitFor(() =>
      expect(mockDeleteDomain).toHaveBeenCalledWith("foo.com", "www.foo.com"),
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
    const dialog = await openRemoval(user, "foo.com");
    expect(dialog).not.toHaveTextContent("redirects to this domain");

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument(),
    );
    // Neither redirects, so either can be removed.
    expect((await openRemoval(user, "www.foo.com")).textContent).toContain(
      "sudo remove www.foo.com",
    );
  });
});

// Render's role table gives a Contributor no "Modify service configuration":
// adding, verifying and removing a custom domain are can_create (w9/m619).
// w4/m989: Render's list over GraphQL's full list (at most 100 a service):
// "Search domains", sortable columns with the name sort ignoring a leading
// www., and pages of 25, 50 or 100.
describe("CustomDomainsSection search, sort and pages (w4/m989)", () => {
  /** `count` unverified subdomains, d000.example.com upward. */
  function manyDomains(count: number): CustomDomainView[] {
    return Array.from({ length: count }, (_, i) => {
      const label = `d${String(i).padStart(3, "0")}`;
      return {
        ...pendingDomain,
        name: `${label}.example.com`,
        dnsRecord: { type: "CNAME", name: label, value: "web.onbex.co" },
      };
    });
  }

  /** The domains in the table, top to bottom. */
  function shownNames() {
    return screen
      .queryAllByRole("button", { name: /^Actions for / })
      .map((b) => b.getAttribute("aria-label")!.replace("Actions for ", ""));
  }

  async function choose(user: User, select: string, option: string) {
    await user.click(screen.getByRole("combobox", { name: select }));
    await user.click(await screen.findByRole("option", { name: option }));
  }

  it("pages 100 domains by 25, 50 and 100", async () => {
    const domains = manyDomains(100);
    mockUseCustomDomains.mockReturnValue(domainsResult([...domains].reverse()));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    // Name ascending first, whatever order the server sent.
    expect(shownNames()).toEqual(domains.slice(0, 25).map((d) => d.name));
    expect(screen.getByText("1 – 25 of 100 items")).toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: "Current page" }),
    ).toHaveTextContent("Page 1");
    expect(
      screen.getByRole("button", { name: "Previous page" }),
    ).toBeDisabled();

    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(shownNames()).toEqual(domains.slice(25, 50).map((d) => d.name));
    expect(screen.getByText("26 – 50 of 100 items")).toBeInTheDocument();

    await choose(user, "Current page", "Page 4");
    expect(shownNames()).toEqual(domains.slice(75).map((d) => d.name));
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();

    // A new page size starts again on the first page.
    await choose(user, "Items to show per page", "50 per page");
    expect(shownNames()).toEqual(domains.slice(0, 50).map((d) => d.name));
    expect(screen.getByText("1 – 50 of 100 items")).toBeInTheDocument();

    await choose(user, "Items to show per page", "100 per page");
    expect(shownNames()).toHaveLength(100);
    expect(screen.getByText("1 – 100 of 100 items")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });

  it("offers the page sizes below the count and the first that covers it", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult(manyDomains(30)));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(
      screen.getByRole("combobox", { name: "Items to show per page" }),
    );
    expect(
      (await screen.findAllByRole("option")).map((o) => o.textContent),
    ).toEqual(["25 per page", "50 per page"]);
  });

  it("shows no page bar while every domain fits on the first page", () => {
    mockUseCustomDomains.mockReturnValue(domainsResult(manyDomains(25)));
    render(<CustomDomainsSection serviceId="web" />);

    expect(shownNames()).toHaveLength(25);
    expect(
      screen.queryByRole("combobox", { name: "Items to show per page" }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: "Next page" })).toBeNull();
  });

  it("searches the names, back on the first page", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult(manyDomains(100)));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Next page" }));
    await user.type(
      screen.getByRole("searchbox", { name: "Search domains" }),
      "D05",
    );

    expect(shownNames()).toEqual(
      Array.from({ length: 10 }, (_, i) => `d05${i}.example.com`),
    );
    expect(screen.queryByRole("button", { name: "Next page" })).toBeNull();

    await press(user, screen.getByRole("button", { name: "Clear search" }));
    expect(
      screen.getByRole("searchbox", { name: "Search domains" }),
    ).toHaveFocus();
    expect(shownNames()).toHaveLength(25);
    expect(shownNames()[0]).toBe("d000.example.com");
  });

  it("says no domain matches, and Reset search brings the list back", async () => {
    mockUseCustomDomains.mockReturnValue(
      domainsResult([pendingDomain, verifiedDomain]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const search = screen.getByRole("searchbox", { name: "Search domains" });
    await user.type(search, "shop");

    expect(
      screen.getByText("No domains match your search."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    // The search stays to be changed.
    expect(search).toHaveValue("shop");

    await press(user, screen.getByRole("button", { name: "Reset search" }));
    expect(search).toHaveValue("");
    expect(search).toHaveFocus();
    expect(shownNames()).toEqual(["api.example.com", "www.example.com"]);
  });

  it("sorts by name ignoring a leading www., so a pair sits together", async () => {
    const named = (name: string, redirectForName: string | null = null) => ({
      ...pendingDomain,
      name,
      redirectForName,
    });
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        named("www.zeta.com", "zeta.com"),
        named("alpha.com"),
        named("zeta.com"),
        named("www.alpha.com", "alpha.com"),
        named("mid.com"),
      ]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    const ascending = [
      "alpha.com",
      "www.alpha.com",
      "mid.com",
      "www.zeta.com",
      "zeta.com",
    ];
    expect(shownNames()).toEqual(ascending);
    const nameHead = screen.getByRole("columnheader", { name: "Name" });
    expect(nameHead).toHaveAttribute("aria-sort", "ascending");

    await user.click(within(nameHead).getByRole("button"));
    expect(nameHead).toHaveAttribute("aria-sort", "descending");
    // A pair keeps its order within its place.
    expect(shownNames()).toEqual([
      "www.zeta.com",
      "zeta.com",
      "mid.com",
      "alpha.com",
      "www.alpha.com",
    ]);
  });

  it("sorts by each status column in Render's order", async () => {
    const conflicted = {
      ...pendingDomain,
      name: "conflict.example.com",
      verificationReason: AAAA_CONFLICT,
    };
    const issuing = {
      ...verifiedDomain,
      name: "issuing.example.com",
      certificateVerified: false,
    };
    const failed = {
      ...verifiedDomain,
      name: "failed.example.com",
      certificateVerified: false,
      certificateReason: CAA_REFUSAL,
    };
    mockUseCustomDomains.mockReturnValue(
      domainsResult([
        verifiedDomain,
        pendingDomain,
        issuing,
        conflicted,
        failed,
      ]),
    );
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    // Render's values as text: error, pending, verified; ties by name.
    await user.click(screen.getByRole("button", { name: "Verified Status" }));
    expect(shownNames()).toEqual([
      "conflict.example.com",
      "api.example.com",
      "failed.example.com",
      "issuing.example.com",
      "www.example.com",
    ]);

    // error, issued, pending, waiting.
    await user.click(
      screen.getByRole("button", { name: "Certificate Status" }),
    );
    expect(
      screen.getByRole("columnheader", { name: "Certificate Status" }),
    ).toHaveAttribute("aria-sort", "ascending");
    expect(shownNames()).toEqual([
      "failed.example.com",
      "www.example.com",
      "issuing.example.com",
      "api.example.com",
      "conflict.example.com",
    ]);

    await user.click(
      screen.getByRole("button", { name: "Certificate Status" }),
    );
    expect(shownNames()).toEqual([
      "api.example.com",
      "conflict.example.com",
      "issuing.example.com",
      "www.example.com",
      "failed.example.com",
    ]);
  });

  it("goes back to the first page when a domain comes or goes", async () => {
    const domains = manyDomains(60);
    mockUseCustomDomains.mockReturnValue(domainsResult(domains));
    const user = userEvent.setup();
    const { rerender } = render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(shownNames()[0]).toBe("d025.example.com");
    mockUseCustomDomains.mockReturnValue(domainsResult(domains.slice(1)));
    rerender(<CustomDomainsSection serviceId="web" />);

    expect(shownNames()[0]).toBe("d001.example.com");
    expect(screen.getByText("1 – 25 of 59 items")).toBeInTheDocument();
  });

  it("goes back to the first page when the sort changes", async () => {
    mockUseCustomDomains.mockReturnValue(domainsResult(manyDomains(60)));
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);

    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(shownNames()[0]).toBe("d025.example.com");
    await user.click(screen.getByRole("button", { name: "Name" }));
    expect(shownNames()[0]).toBe("d059.example.com");
    expect(screen.getByText("1 – 25 of 60 items")).toBeInTheDocument();
  });
});

// w4/m989: the Add flow's and the list's words, in every language.
describe("CustomDomainsSection Add flow and list in every language (w4/m989)", () => {
  afterEach(async () => {
    await act(() => switchLanguage("en"));
  });

  it.each(SUPPORTED_LANGUAGES.filter((lng) => lng !== "en"))(
    "%s",
    async (lng) => {
      await act(() => switchLanguage(lng));
      const translated = (key: string, values?: Record<string, unknown>) => {
        const message = i18n.t(key, values);
        expect(message).not.toBe(i18n.t(key, { ...values, lng: "en" }));
        return message;
      };
      const many = Array.from({ length: 30 }, (_, i) => ({
        ...pendingDomain,
        // After the pair's name, so the pair is on the first page.
        name: `x${String(i).padStart(2, "0")}.example.com`,
      }));
      mockUseCustomDomains.mockReturnValue(
        domainsResult([apexDomain, wwwSiblingDomain, ...many]),
      );
      const user = userEvent.setup();
      render(<CustomDomainsSection serviceId="web" />);

      // The pages.
      expect(
        screen.getByText(
          translated("common.paginationRange", {
            start: 1,
            end: 25,
            total: 32,
          }),
        ),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("combobox", {
          name: translated("common.paginationPageSize"),
        }),
      ).toHaveTextContent(translated("common.paginationPerPage", { size: 25 }));
      expect(
        screen.getByRole("combobox", {
          name: translated("common.paginationCurrentPage"),
        }),
      ).toHaveTextContent(translated("common.paginationPage", { page: 1 }));
      for (const key of [
        "common.paginationPrevious",
        "common.paginationNext",
      ]) {
        expect(
          screen.getByRole("button", { name: translated(key) }),
        ).toBeInTheDocument();
      }

      // The search.
      const search = screen.getByRole("searchbox", {
        name: translated("services.domainSearch"),
      });
      await user.type(search, "shop");
      expect(
        screen.getByText(translated("services.domainNoMatch")),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", {
          name: translated("common.clearSearch"),
        }),
      ).toBeInTheDocument();
      await user.click(
        screen.getByRole("button", {
          name: translated("services.domainResetSearch"),
        }),
      );

      // The pair's DNS details.
      await user.click(
        screen.getByRole("button", {
          name: i18n.t("services.domainActionsMenu", { domain: "foo.com" }),
        }),
      );
      await user.click(
        await screen.findByRole("menuitem", {
          name: i18n.t("services.domainViewDnsDetails"),
        }),
      );
      const details = await screen.findByRole("dialog");
      expect(details).toHaveTextContent(
        translated("services.domainPairRecords", { www: "www" }),
      );
      expect(
        within(details).getByRole("list", {
          name: translated("services.domainSetupProgress"),
        }),
      ).toHaveTextContent(
        `${translated("services.domainStepChooseName")} (${translated("services.domainStepCompleted")})`,
      );
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());

      // The Add dialog: its steps, its field, its refusals and its preview.
      await user.click(
        screen.getByRole("button", { name: i18n.t("services.domainAdd") }),
      );
      const add = await screen.findByRole("dialog");
      for (const key of [
        "services.domainStepChooseName",
        "services.domainStepAddDns",
      ]) {
        expect(add).toHaveTextContent(translated(key));
      }
      const field = within(add).getByLabelText(
        translated("services.domainNameLabel"),
      );
      const submit = within(add).getByRole("button", {
        name: i18n.t("services.domainAddButton"),
      });
      await user.click(submit);
      expect(within(add).getByRole("alert")).toHaveTextContent(
        translated("services.domainRequired"),
      );
      await user.type(field, "not a domain");
      await user.click(submit);
      expect(within(add).getByRole("alert")).toHaveTextContent(
        translated("services.domainInvalid"),
      );
      await user.clear(field);
      await user.type(field, "www.example.com");
      const preview = translated("services.domainRedirectPreview", {
        redirect: translated("services.domainRedirectLink"),
        from: "example.com",
        to: "www.example.com",
      });
      await waitFor(() =>
        expect(within(add).getByRole("status")).toHaveTextContent(preview),
      );
    },
  );
});

describe("CustomDomainsSection role gating (w9/m619)", () => {
  afterEach(() => {
    vi.mocked(useCapabilities).mockReturnValue(mockCapabilities());
  });

  it("holds add, verify and remove for a contributor", async () => {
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

    // Render offers the row's Verify only to a role that may run it.
    expect(
      screen.queryByRole("button", { name: "Verify (api.example.com)" }),
    ).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Actions for api.example.com" }),
    );
    const remove = await screen.findByRole("menuitem", {
      name: "Remove domain",
    });
    expect(remove).toHaveAttribute("aria-disabled", "true");
    await user.click(remove);
    expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
    await user.keyboard("{Escape}");

    // The DNS details stay open to a contributor, their Verify held.
    await user.click(
      screen.getByRole("button", { name: "Actions for api.example.com" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "View DNS details" }),
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("button", { name: "Verify" }),
    ).toBeDisabled();

    expect(mockAddDomain).not.toHaveBeenCalled();
    expect(mockVerifyDomain).not.toHaveBeenCalled();
    expect(mockDeleteDomain).not.toHaveBeenCalled();
  });

  it("leaves add, verify and remove enabled for a developer", async () => {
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
      screen.getByRole("button", { name: "Verify (api.example.com)" }),
    ).toBeEnabled();
    expect(await openRemoval(user, "api.example.com")).toBeInTheDocument();
  });
});

// Each word the rows, the DNS details and the removal show, in every language
// the dashboard ships (w4/m968): every locale has its own message, and the
// section renders it.
describe("CustomDomainsSection rows in every language (w4/m968)", () => {
  afterEach(async () => {
    await act(() => switchLanguage("en"));
  });

  it.each(SUPPORTED_LANGUAGES.filter((lng) => lng !== "en"))(
    "%s",
    async (lng) => {
      await act(() => switchLanguage(lng));
      const t = (key: string, values?: Record<string, string>) =>
        i18n.t(key, values);
      const translated = (key: string, values?: Record<string, string>) => {
        const message = t(key, values);
        expect(message).not.toBe(i18n.t(key, { ...values, lng: "en" }));
        return message;
      };
      const failedCertificate = {
        ...verifiedDomain,
        certificateVerified: false,
        certificateReason: CAA_REFUSAL,
      };
      const conflicted = {
        ...pendingDomain,
        verificationReason: AAAA_CONFLICT,
      };
      mockUseCustomDomains.mockReturnValue(
        domainsResult([
          failedCertificate,
          conflicted,
          verifiedPair(apexDomain),
        ]),
      );
      const user = userEvent.setup();
      render(<CustomDomainsSection serviceId="web" />);

      for (const key of [
        "services.domainVerificationError",
        "services.domainWaitingForVerification",
        "services.domainCertError",
        "services.domainCertIssued",
      ]) {
        expect(screen.getAllByText(translated(key)).length).toBeGreaterThan(0);
      }
      expect(
        screen.getByRole("button", {
          name: t("services.domainVerifyAria", {
            action: translated("services.domainRetryVerification"),
            domain: "api.example.com",
          }),
        }),
      ).toBeInTheDocument();

      await user.click(
        screen.getByRole("button", {
          name: t("services.domainActionsMenu", { domain: "api.example.com" }),
        }),
      );
      await user.click(
        await screen.findByRole("menuitem", {
          name: translated("services.domainViewDnsDetails"),
        }),
      );
      const details = await screen.findByRole("dialog");
      expect(
        within(details).getByRole("heading", {
          name: translated("services.domainDnsVerifyTitle"),
        }),
      ).toBeInTheDocument();
      expect(details).toHaveTextContent(
        translated("services.domainNotVerifiedNotice", {
          name: "api.example.com",
        }),
      );
      expect(details).toHaveTextContent(
        translated("services.domainCheckRecords", {
          aaaa: translated("services.domainAaaaRecords"),
          caa: translated("services.domainCaaRecords"),
        }),
      );
      await user.keyboard("{Escape}");
      await waitFor(() =>
        expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
      );

      await user.click(
        screen.getByRole("button", {
          name: t("services.domainActionsMenu", { domain: "foo.com" }),
        }),
      );
      await user.click(
        await screen.findByRole("menuitem", {
          name: translated("services.domainRemove"),
        }),
      );
      const removal = await screen.findByRole("alertdialog");
      for (const line of [
        translated("services.domainRemoveTitle"),
        translated("services.domainRemoveStopsServing", { name: "foo.com" }),
        translated("services.domainRemoveConfirm"),
        translated("services.domainRemoveDnsAdvice"),
        translated("services.domainRemoveSudoPrompt", {
          phrase: "sudo remove foo.com",
        }),
      ]) {
        expect(removal).toHaveTextContent(line);
      }
    },
  );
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

  // w4/849: Render puts Add under the list and above the usage line.
  it("puts the Add button after the list and before the usage line", () => {
    owner({ limitReached: priced });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    renderInWorkspace();
    const follows = (a: Node, b: Node) =>
      Boolean(a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING);
    const list = screen.getByRole("table");
    const add = screen.getByRole("button", { name: /^Add Custom Domain/ });
    const usage = sentence(
      "You have used 2 / 2 custom domains included with your workspace plan, plus 1 more at $0.175 per month each.",
    );
    expect(follows(list, add)).toBe(true);
    expect(follows(add, usage)).toBe(true);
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
    // Render's paywall footer: Upgrade to the next plan, then Learn more.
    expect(
      within(popover).getByRole("link", { name: "Upgrade" }),
    ).toHaveAttribute("href", expect.stringContaining("/billing/update-plan"));
    expect(
      within(popover).getByRole("link", { name: "Learn more" }),
    ).toHaveAttribute("href", CUSTOM_DOMAINS_DOCS_URL);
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
    await user.click(
      screen.getByRole("button", { name: /^Add Custom Domain/ }),
    );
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
    // Render's paywall footer: the step, then Learn more; its limit badge
    // sits beside the button's label.
    expect(
      within(popover).getByRole("link", { name: "Learn more" }),
    ).toHaveAttribute("href", CUSTOM_DOMAINS_DOCS_URL);
    expect(
      screen.getByRole("button", { name: /^Add Custom Domain/ }),
    ).toHaveTextContent("2/2");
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
    await user.click(
      screen.getByRole("button", { name: /^Add Custom Domain/ }),
    );
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(
      within(popover).getByText(
        "Your workspace can't be billed for more custom domains right now. Ask a workspace admin to check its billing settings.",
      ),
    ).toBeInTheDocument();
    expect(
      within(popover).queryByRole("link", { name: "View Billing" }),
    ).toBeNull();
    expect(
      within(popover).getByRole("link", { name: "Learn more" }),
    ).toBeInTheDocument();
  });

  // w2/m1124: a billing manager told to contact support gets the link.
  it("links support from a billing manager's refused-add popover", async () => {
    owner({
      refusal: CustomDomainCreateEligibilityReason.BillingBlocked,
      limitReached: priced,
    });
    mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
    const user = userEvent.setup();
    renderInWorkspace();
    await user.click(
      screen.getByRole("button", { name: /^Add Custom Domain/ }),
    );
    const popover = await screen.findByRole("dialog", { name: "Acme" });
    expect(
      within(popover).getByText(/Check your billing settings, or/),
    ).toHaveTextContent("or contact support if this persists.");
    expect(
      within(popover).getByRole("link", { name: "contact support" }),
    ).toHaveAttribute("href", SUPPORT_CONTACT_URL);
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
  it.each(SUPPORTED_LANGUAGES.filter((lng) => lng !== "en"))(
    "words both paywall popovers' Upgrade and Learn more buttons in %s",
    async (lng) => {
      await act(() => switchLanguage(lng));
      try {
        const upgrade = i18n.t("workspaces.paywallUpgrade");
        const learnMore = i18n.t("workspaces.paywallLearnMore");
        expect(upgrade).not.toBe(
          i18n.t("workspaces.paywallUpgrade", { lng: "en" }),
        );
        expect(learnMore).not.toBe(
          i18n.t("workspaces.paywallLearnMore", { lng: "en" }),
        );
        owner({
          refusal: CustomDomainCreateEligibilityReason.BillingBlocked,
          limitReached: priced,
        });
        mockUseCustomDomains.mockReturnValue(domainsResult([verifiedDomain]));
        const user = userEvent.setup();
        renderInWorkspace();
        await user.click(
          screen.getByRole("button", {
            name: i18n.t("services.domainLimitHelp"),
          }),
        );
        const help = await screen.findByRole("dialog", { name: "Acme" });
        expect(
          within(help).getByRole("link", { name: upgrade }),
        ).toBeInTheDocument();
        expect(
          within(help).getByRole("link", { name: learnMore }),
        ).toHaveAttribute("href", CUSTOM_DOMAINS_DOCS_URL);
        await user.keyboard("{Escape}");
        await user.click(
          screen.getByRole("button", {
            name: new RegExp(`^${i18n.t("services.domainAdd")}`),
          }),
        );
        const refused = await screen.findByRole("dialog", { name: "Acme" });
        expect(
          within(refused).getByRole("link", { name: learnMore }),
        ).toHaveAttribute("href", CUSTOM_DOMAINS_DOCS_URL);
      } finally {
        await act(() => switchLanguage("en"));
      }
    },
  );
});

// The row whose menu opened the dialog goes with its domain, and the next Tab
// starts from the control that follows, not from the top of the page.
describe("where the keyboard goes when a domain is removed (w3-routine/327)", () => {
  const domain = (name: string): CustomDomainView => ({
    ...verifiedDomain,
    name,
  });

  it.each([
    [
      "a middle one, to the next row",
      ["a.example.com", "b.example.com", "c.example.com"].map(domain),
      "b.example.com",
      ["a.example.com", "c.example.com"],
      "Actions for c.example.com",
    ],
    [
      "the last row, to the one above it",
      ["a.example.com", "b.example.com"].map(domain),
      "b.example.com",
      ["a.example.com"],
      "Actions for a.example.com",
    ],
    [
      "one of a pair, to the row after both",
      [apexDomain, wwwSiblingDomain, domain("zoo.example.com")],
      "foo.com",
      ["zoo.example.com"],
      "Actions for zoo.example.com",
    ],
    [
      "the only one, to Add Custom Domain",
      [domain("a.example.com")],
      "a.example.com",
      [],
      "Add Custom Domain",
    ],
  ])("%s", async (_name, domains, removed, left, next) => {
    mockUseCustomDomains.mockReturnValue(domainsResult(domains));
    mockDeleteDomain.mockImplementation(async () => {
      mockUseCustomDomains.mockReturnValue(
        domainsResult(domains.filter(({ name }) => left.includes(name))),
      );
      return true;
    });
    const user = userEvent.setup();
    render(<CustomDomainsSection serviceId="web" />);
    const dialog = within(await openRemoval(user, removed));
    await user.type(
      dialog.getByLabelText("Sudo Command"),
      `sudo remove ${removed}`,
    );
    await press(
      user,
      dialog.getByRole("button", { name: /^Remove Custom Domains?$/ }),
    );
    await waitFor(() =>
      expect(screen.getByRole("button", { name: next })).toHaveFocus(),
    );
  });
});

import { useCallback, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { shownName } from "@/common/lib/utils/shown-name";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { SupportLink } from "@/common/components/support-link";
import { withSupport } from "@/common/lib/with-support";
import {
  Plus,
  Check,
  MoreHorizontal,
  Trash2,
  CheckCircle2,
  Clock,
  ExternalLink,
  FileText,
  Loader2,
  RefreshCw,
  Search,
  TriangleAlert,
  X,
} from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@/common/components/ui/table";
import { PaginationBar } from "@/common/components/pagination-bar";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Badge } from "@/common/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { Separator } from "@/common/components/ui/separator";
import { CopyButton } from "@/common/components/copy-button";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { PlanBillingLink } from "@/common/components/plan-billing-link";
import { useDebounce } from "@/common/hooks/use-debounce";
import { rowButton, useFocusNext } from "@/common/hooks/use-focus-next";
import { usePagination } from "@/common/hooks/use-pagination";
import { useTranslations } from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { cn } from "@/common/lib/utils/utils";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import {
  nextSortState,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import {
  useCustomDomains,
  useCustomDomainMutations,
  type AddDomainError,
  type AddedDomain,
  type DomainHolder,
} from "@/features/services/hooks/use-custom-domains";
import { PlatformSubdomainRow } from "@/features/services/components/platform-subdomain-section";
import {
  AddDomainRefused,
  AdditionalCharges,
  CUSTOM_DOMAINS_DOCS_URL,
  DOMAIN_DOCS_CAA_ANCHOR,
  DOMAIN_DOCS_PAIRING_ANCHOR,
  DOMAIN_DOCS_DNS_ANCHOR,
  DOMAIN_DOCS_PROPAGATION_ANCHOR,
  CustomDomainsUsageBanner,
  Strong,
} from "@/features/services/components/custom-domain-allowance";
import {
  useCustomDomainOwner,
  type CustomDomainLimit,
} from "@/features/services/hooks/use-custom-domain-owner";
import {
  pairedSibling,
  type CustomDomainView,
  type ServiceView,
} from "@/features/services/types";
import { dnsInstructionZone } from "@/features/services/lib/dns-instruction-host";
import {
  domainNameError,
  domainRedirectPreview,
  normalizedDomainName,
  type DomainNameError,
} from "@/features/services/lib/custom-domain-name";
import {
  DEFAULT_DOMAIN_SORT,
  dnsDetailsPair,
  searchDomains,
  sortDomains,
  type DomainSortKey,
} from "@/features/services/lib/custom-domain-list";
import {
  domainCertificateStatus,
  domainDnsStatus,
  domainVerifyAction,
  type DomainCertificateStatus,
  type DomainDnsStatus,
} from "@/features/services/lib/custom-domain-status";

/**
 * The Custom Domains section of the service Settings tab (Render dashboard shape,
 * captured live 2026-07-09; its rows and dialogs as Render's dashboard bundle
 * has them, read 2026-12-11, w4/m968): a table of domains with Render's
 * Verified Status and Certificate Status words, a Verify control only where a
 * check can help, View DNS details and Remove domain in each row's menu (none
 * on the redirecting half of a www/apex pair), and an "Add Custom Domain"
 * dialog. All over bex-api's custom-domains GraphQL (docs/ADR006-bex-api.md),
 * a veneer over App.spec.hosts[]. With the service's workspace (`ownerId`) it
 * also shows, as Render's does, the plan's custom domains once all are used,
 * the Add dialog's Additional Charges, and why an add would be refused in
 * place of the Add button (w4/m967). As Render's (w4/m989), the list has
 * "Search domains", sortable columns and pages of 25, 50 or 100, a service
 * with no domains shows the Add button alone, and the Add dialog's second
 * step is the new domain's DNS details.
 */
export function CustomDomainsSection({
  serviceId,
  ownerId,
  subdomain,
}: {
  serviceId: string;
  /** The service's workspace, whose plan's custom domains and billing decide
   *  what an add costs and whether it is allowed. */
  ownerId?: string | null;
  /** When set, the platform-subdomain toggle nests at the bottom of this card
   *  (Render folds "Render Subdomain" into Custom Domains, w5/m52). Omitted for
   *  service types without a public platform subdomain. */
  subdomain?: {
    url: string | null;
    renderSubdomainPolicy: string | null | undefined;
    /** The service's name and type, which its typed confirmation names. */
    service: Pick<ServiceView, "name" | "type">;
  };
}) {
  const { t } = useTranslations();
  const { domains, error, stale, refetch } = useCustomDomains(serviceId);
  const owner = useCustomDomainOwner(ownerId);
  const refetchOwner = owner.refetch;
  // A write can change what the workspace counts and so whether the next
  // add is allowed: read both again.
  const refetchAll = useCallback(() => {
    refetchOwner();
    return refetch();
  }, [refetch, refetchOwner]);
  const {
    addDomain,
    addError,
    clearAddError,
    deleteDomain,
    verifyDomain,
    busy,
  } = useCustomDomainMutations(serviceId, refetchAll);
  // Render keeps, for the page's life, which domains a check ran on: an
  // unverified one then reads "Verification Error" and offers "Retry
  // Verification".
  const [verifyAttempted, setVerifyAttempted] = useState<ReadonlySet<string>>(
    () => new Set(),
  );
  const [verifying, setVerifying] = useState<string | null>(null);
  // The domain whose DNS details are open, looked up in the live list so the
  // dialog follows each poll and closes if the domain goes.
  const [dnsDetailsName, setDnsDetailsName] = useState<string | null>(null);
  const dnsDetails = dnsDetailsName
    ? (domains.find((d) => d.name === dnsDetailsName) ?? null)
    : null;

  // Checks each domain in turn: one from its row, or both halves of a pair
  // from its DNS details, as Render's does.
  const verify = useCallback(
    async (targets: readonly CustomDomainView[]) => {
      let newlyVerified = false;
      let unverified: string | null = null;
      for (const domain of targets) {
        setVerifying(domain.name);
        const fresh = await verifyDomain(domain);
        setVerifying(null);
        if (!fresh) continue;
        setVerifyAttempted((names) =>
          names.has(domain.name) ? names : new Set(names).add(domain.name),
        );
        if (domain.dnsVerified) continue;
        if (fresh.dnsVerified) newlyVerified = true;
        else unverified ??= domain.name;
      }
      // As on Render: a check that verified the domain closes its DNS
      // details, and one that left it unverified opens them.
      if (unverified) setDnsDetailsName((open) => open ?? unverified);
      else if (newlyVerified) setDnsDetailsName(null);
    },
    [verifyDomain],
  );

  const [query, setQuery] = useState("");
  const [sort, setSort] =
    useState<SortState<DomainSortKey>>(DEFAULT_DOMAIN_SORT);
  // `domains` is a new list on every render, so this runs every render:
  // at most 100 domains a service.
  const rows = sortDomains(
    searchDomains(domains, query),
    sort,
    verifyAttempted,
  );
  const { pageRows, resetPageIndex, bar } = usePagination(rows);
  // A new search or sort starts again on the first page, as Render's does.
  const search = (value: string) => {
    setQuery(value);
    resetPageIndex();
  };
  const sortBy = (key: DomainSortKey) => {
    setSort((current) => nextSortState(current, key));
    resetPageIndex();
  };
  const sortDirection = (key: DomainSortKey) =>
    sort.key === key ? sort.direction : null;

  // The row that opened the dialog goes with its domain.
  const listRef = useRef<HTMLDivElement>(null);
  const addRef = useRef<HTMLDivElement>(null);
  const focusNext = useFocusNext();
  const removeDomain = async (name: string, sibling?: string) => {
    const before = pageRows.slice(
      0,
      pageRows.findIndex((row) => row.name === name),
    );
    const index = before.filter((row) => row.name !== sibling).length;
    const removed = await deleteDomain(name, sibling);
    if (removed) {
      focusNext(
        () =>
          rowButton(listRef.current, index) ??
          // None left, or none that the search matches.
          listRef.current?.querySelector("input") ??
          addRef.current?.querySelector("button, a"),
      );
    }
    return removed;
  };

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle>{t("services.domainsTitle")}</CardTitle>
          <CardDescription className="mt-1.5">
            {t("services.domainsDescription")}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        {stale ? <RefreshErrorNotice /> : null}
        {error && !stale ? (
          // Render's warning when the list cannot be read.
          <p role="alert" className="flex items-start gap-2 text-sm">
            <TriangleAlert
              aria-hidden="true"
              className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
            />
            {t("services.domainsLoadError")}
          </p>
        ) : domains.length === 0 ? null : (
          // Render's list: no domains, no list, and the Add button alone. The
          // first read draws none either, as in the page's loading frame, so
          // the sections below move at most once, when a list arrives (w1/288).
          <div ref={listRef} className="space-y-4">
            <DomainSearch value={query} onChange={search} />
            {rows.length === 0 ? (
              <div className="text-muted-foreground flex flex-wrap items-center justify-center gap-2 rounded-md border px-4 py-6 text-sm">
                <Search aria-hidden="true" className="size-4" />
                <span className="text-foreground font-medium">
                  {t("services.domainNoMatch")}
                </span>
                <Button
                  variant="link"
                  className="h-auto p-0"
                  onClick={() => search("")}
                >
                  {t("services.domainResetSearch")}
                </Button>
              </div>
            ) : (
              <>
                {/* A phone reads each domain as a block, not a table it has to
                    scroll sideways: the name takes the first line, its two
                    statuses and actions the second. The column heads stay for
                    assistive tech. */}
                <Table className="max-lg:block max-lg:[&_tbody]:block max-lg:[&_td]:block max-lg:[&_td]:whitespace-normal max-lg:[&_thead]:sr-only max-lg:[&_tr]:flex max-lg:[&_tr]:flex-wrap max-lg:[&_tr]:items-center">
                  <TableHeader>
                    <TableRow>
                      <SortableTableHead
                        label={t("services.domainColName")}
                        sortDirection={sortDirection("name")}
                        onSort={() => sortBy("name")}
                      />
                      <SortableTableHead
                        label={t("services.domainColVerified")}
                        sortDirection={sortDirection("verified")}
                        onSort={() => sortBy("verified")}
                      />
                      <SortableTableHead
                        label={t("services.domainColCertificate")}
                        sortDirection={sortDirection("certificate")}
                        onSort={() => sortBy("certificate")}
                      />
                      <TableHead className="sr-only text-right">
                        {t("services.domainColActions")}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {pageRows.map((domain) => (
                      <CustomDomainRow
                        key={domain.name}
                        domain={domain}
                        sibling={pairedSibling(domain, domains)}
                        verifyAttempted={verifyAttempted.has(domain.name)}
                        verifying={verifying === domain.name}
                        onVerify={(d) => verify([d])}
                        onViewDnsDetails={setDnsDetailsName}
                        onDelete={removeDomain}
                        busy={busy}
                      />
                    ))}
                  </TableBody>
                </Table>
                {bar ? <PaginationBar {...bar} /> : null}
              </>
            )}
          </div>
        )}
        {dnsDetails ? (
          <DnsDetailsDialog
            domain={dnsDetails}
            pair={dnsDetailsPair(dnsDetails, domains)}
            verifyAttempted={verifyAttempted}
            verifying={verifying}
            busy={busy}
            onVerify={(targets) => void verify(targets)}
            onClose={() => setDnsDetailsName(null)}
          />
        ) : null}
        {/* Render puts "Add Custom Domain", or what replaces it, under the
            list and above the usage line (w4/849). */}
        <div ref={addRef}>
          {ownerId && owner.refusal ? (
            <AddDomainRefused
              ownerId={ownerId}
              refusal={owner.refusal}
              limit={owner.limitReached}
            />
          ) : (
            <AddDomainButton
              addDomain={addDomain}
              addError={addError}
              clearAddError={clearAddError}
              disabled={busy}
              limit={owner.limitReached}
              onAdded={setDnsDetailsName}
            />
          )}
        </div>
        {ownerId && owner.limitReached ? (
          <CustomDomainsUsageBanner
            ownerId={ownerId}
            limit={owner.limitReached}
          />
        ) : null}
        {subdomain && (
          <>
            <Separator />
            <PlatformSubdomainRow
              serviceId={serviceId}
              service={subdomain.service}
              url={subdomain.url}
              renderSubdomainPolicy={subdomain.renderSubdomainPolicy}
              domains={domains}
            />
          </>
        )}
      </CardContent>
    </Card>
  );
}

/** Render's "Search domains", with a clear button once it has text. */
function DomainSearch({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="relative">
      <Search
        aria-hidden="true"
        className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
      />
      <Input
        type="search"
        value={value}
        onChange={(event) => onChange(event.target.value)}
        placeholder={t("services.domainSearch")}
        aria-label={t("services.domainSearch")}
        className="truncate pr-10 pl-9 [&::-webkit-search-cancel-button]:hidden"
      />
      {value ? (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("services.domainSearchClear")}
          className="absolute top-1/2 right-1 size-8 -translate-y-1/2 pointer-coarse:size-10"
          onClick={() => onChange("")}
        >
          <X />
        </Button>
      ) : null}
    </div>
  );
}

/** One domain row: the FQDN as an external link, its two statuses, a Verify
 *  control when a check can help, and the menu with View DNS details and Remove
 *  domain. `sibling` is the www<->apex domain bex auto-paired alongside this one
 *  (w6/m23, null if this domain wasn't part of an auto-pair) — surfaced as a
 *  small note so a tenant who only typed one hostname understands where the
 *  second row came from. As on Render, the redirecting half has no Remove: it
 *  goes with its canonical domain. */
function CustomDomainRow({
  domain,
  sibling,
  verifyAttempted,
  verifying,
  onVerify,
  onViewDnsDetails,
  onDelete,
  busy,
}: {
  domain: CustomDomainView;
  sibling: CustomDomainView | null;
  verifyAttempted: boolean;
  /** A check of this domain is in flight. */
  verifying: boolean;
  onVerify: (domain: CustomDomainView) => Promise<void>;
  onViewDnsDetails: (name: string) => void;
  onDelete: (name: string, sibling?: string) => Promise<boolean>;
  busy: boolean;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const [removing, setRemoving] = useState(false);
  const dns = domainDnsStatus(domain, verifyAttempted);
  const certificate = domainCertificateStatus(domain);
  const verifyAction = domainVerifyAction(dns, certificate);
  const removable = !domain.redirectForName;

  return (
    <TableRow>
      <TableCell className="font-medium max-lg:min-w-0 max-lg:grow max-lg:basis-[calc(100%-6rem)] max-lg:pb-0">
        {domain.name.startsWith("*.") ? (
          <span
            title={domain.name}
            className="inline-flex max-w-full items-center"
          >
            {/* Wildcard domains have no clickable browser URL (https://*.example.com is invalid). */}
            <span className="min-w-0 truncate">{domain.name}</span>
          </span>
        ) : (
          <a
            href={`https://${domain.name}`}
            target="_blank"
            rel="noreferrer"
            title={domain.name}
            className="inline-flex max-w-full items-center gap-1 hover:underline"
          >
            {/* One line, ellipsized: wrapped at its hyphen ("www.eden-" /
                "cms.com") the name read as two hosts. */}
            <span className="min-w-0 truncate">{domain.name}</span>
            <ExternalLink className="text-muted-foreground size-3 shrink-0" />
          </a>
        )}
        {/* Render's tag beside the name; the canonical row says nothing of its partner. */}
        {domain.redirectForName && (
          <Badge variant="outline" className="ml-2 font-normal">
            {t("services.domainRedirectsTo", {
              canonical: domain.redirectForName,
            })}
          </Badge>
        )}
      </TableCell>
      {/* Stacked (below `lg`), the statuses take the second line under
          the name and its actions, each named by its column. */}
      <TableCell className="max-lg:order-2 max-lg:basis-full max-lg:py-1">
        <span className="text-muted-foreground mr-1.5 text-xs lg:hidden">
          {t("services.domainColVerified")}
        </span>
        <DnsStatusBadge status={dns} reason={domain.verificationReason} />
      </TableCell>
      <TableCell className="max-lg:order-2 max-lg:basis-full max-lg:py-1">
        <span className="text-muted-foreground mr-1.5 text-xs lg:hidden">
          {t("services.domainColCertificate")}
        </span>
        <CertificateStatusBadge
          status={certificate}
          reason={domain.certificateReason}
        />
      </TableCell>
      <TableCell className="text-right whitespace-nowrap max-lg:order-1 max-lg:flex max-lg:shrink-0 max-lg:items-center max-lg:justify-end max-lg:pb-0">
        {/* Render offers Verify only to a role that may run it. */}
        {verifyAction && !gate.denied ? (
          <VerifyDomainButton
            domain={domain.name}
            action={verifyAction}
            verifying={verifying}
            disabled={busy}
            onClick={() => void onVerify(domain)}
          />
        ) : null}
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              data-row-button
              variant="ghost"
              size="icon-sm"
              disabled={busy}
              aria-label={t("services.domainActionsMenu", {
                domain: domain.name,
              })}
            >
              <MoreHorizontal />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => onViewDnsDetails(domain.name)}>
              <FileText /> {t("services.domainViewDnsDetails")}
            </DropdownMenuItem>
            {removable ? (
              <PermissionMenuItem
                variant="destructive"
                disabled={busy || gate.denied}
                permissionReason={gate.reason}
                onSelect={() => setRemoving(true)}
              >
                <Trash2 /> {t("services.domainRemove")}
              </PermissionMenuItem>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
        {removable ? (
          <RemoveDomainDialog
            open={removing}
            domain={domain}
            sibling={sibling}
            busy={busy}
            onClose={() => setRemoving(false)}
            onRemove={() => onDelete(domain.name, sibling?.name)}
          />
        ) : null}
      </TableCell>
    </TableRow>
  );
}

/** Render's row control: an icon button whose tooltip says what it does,
 *  "Verify", "Retry Verification" or, while the check runs, "Verifying...".
 *  Its accessible name also names the domain, as the row's menu does (w4/540). */
function VerifyDomainButton({
  domain,
  action,
  verifying,
  disabled,
  onClick,
}: {
  domain: string;
  action: "verify" | "retry";
  verifying: boolean;
  disabled: boolean;
  onClick: () => void;
}) {
  const { t } = useTranslations();
  const label = verifying
    ? t("services.domainVerifying")
    : action === "retry"
      ? t("services.domainRetryVerification")
      : t("services.domainVerify");
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={disabled || verifying}
          aria-label={t("services.domainVerifyAria", { action: label, domain })}
          onClick={onClick}
        >
          {verifying ? <Loader2 className="animate-spin" /> : <RefreshCw />}
        </Button>
      </TooltipTrigger>
      <TooltipContent>{label}</TooltipContent>
    </Tooltip>
  );
}

/** Render's "Remove Custom Domain": what removing the domain means in its
 *  state, the domain's redirecting partner that goes with it, the advice to
 *  remove its DNS records, and the typed `sudo remove <name>`. */
function RemoveDomainDialog({
  open,
  domain,
  sibling,
  busy,
  onClose,
  onRemove,
}: {
  open: boolean;
  domain: CustomDomainView;
  sibling: CustomDomainView | null;
  busy: boolean;
  onClose: () => void;
  onRemove: () => Promise<boolean>;
}) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const phrase = `sudo remove ${domain.name}`;
  const name = { name: <Strong>{domain.name}</Strong> };
  const close = () => {
    setTyped("");
    onClose();
  };
  async function remove() {
    if (!sudoCommandMatches(typed, phrase)) return;
    // Closed either way, as Render's is: a failure is the toast's to say.
    await onRemove();
    close();
  }
  const body = !domain.dnsVerified
    ? [
        withSupport((values) =>
          t("services.domainRemoveVerifyingSupport", values),
        ),
        t("services.domainRemoveVerifyingDelay"),
        withNodes(name, (values) =>
          t("services.domainRemoveConfirmNamed", values),
        ),
      ]
    : !domain.certificateVerified
      ? [
          withSupport((values) =>
            t("services.domainRemoveIssuingSupport", values),
          ),
          t("services.domainRemoveIssuingDelay"),
          withNodes(name, (values) =>
            t("services.domainRemoveConfirmNamed", values),
          ),
        ]
      : [
          withNodes(name, (values) =>
            t("services.domainRemoveStopsServing", values),
          ),
          t("services.domainRemoveConfirm"),
        ];
  const title = t("services.domainRemoveTitle");
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) close();
      }}
      title={title}
      description={
        <span className="block space-y-2">
          {body.map((paragraph, i) => (
            <span key={i} className="block">
              {paragraph}
            </span>
          ))}
        </span>
      }
      cancelLabel={t("services.domainCancel")}
      confirmLabel={
        <>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {title}
        </>
      }
      confirmDisabled={!sudoCommandMatches(typed, phrase)}
      pending={busy}
      closeOnConfirm={false}
      onConfirm={() => void remove()}
    >
      <div className="text-muted-foreground space-y-2 text-sm">
        {/* bex-api removes the auto-added redirecting half with it. */}
        {sibling ? (
          <p>
            {withNodes(
              {
                sibling: <Strong>{sibling.name}</Strong>,
              },
              (values) => t("services.domainRemovePartner", values),
            )}
          </p>
        ) : null}
        <p>{t("services.domainRemoveDnsAdvice")}</p>
      </div>
      <SudoCommandField
        id={`remove-domain-${domain.name}`}
        promptKey="services.domainRemoveSudoPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
      />
    </ConfirmDialog>
  );
}

/** The apex/subdomain guidance line + the DNS record to create (Type/Host/Target
 *  with copy buttons), or a fallback when the backend couldn't derive the target.
 *  One per domain in the DNS details: two for a www/apex pair. */
function DnsRecordFields({ domain }: { domain: CustomDomainView }) {
  const { t } = useTranslations();
  const record = domain.dnsRecord;
  const zone = dnsInstructionZone(domain);
  return (
    <div className="@container min-w-0 space-y-3">
      <p className="text-muted-foreground text-sm">
        {domain.domainType === "apex"
          ? t("services.domainDnsApexGuidance", { zone })
          : t("services.domainDnsSubdomainGuidance", { zone })}
      </p>
      {record ? (
        <DnsRecordFieldsRow record={record} subject={domain.name} />
      ) : (
        <p className="text-muted-foreground text-sm italic">
          {t("services.domainDnsUnavailable")}
        </p>
      )}
      {domain.challengeRecord ? (
        <>
          <p className="text-muted-foreground text-sm">
            {t("services.domainDnsWildcardChallenge")}
          </p>
          <DnsRecordFieldsRow
            record={domain.challengeRecord}
            subject={`${domain.name} (${domain.challengeRecord.name})`}
          />
        </>
      ) : null}
      {domain.domainType === "apex" &&
      (domain.edgeAddresses ?? []).length > 0 ? (
        <>
          <p className="text-muted-foreground text-sm">
            {t("services.domainDnsApexFallback")}
          </p>
          {(domain.edgeAddresses ?? []).map((addr) => (
            <DnsRecordFieldsRow
              key={addr}
              record={{ type: "A", name: "@", value: addr }}
              subject={`${domain.name} (${addr})`}
            />
          ))}
        </>
      ) : null}
    </div>
  );
}

/** What every domain's records need, said once under them however many
 *  domains the DNS details list. */
function DnsRecordHints() {
  const { t } = useTranslations();
  return (
    <div className="space-y-3">
      {/* Render's DNS guides all tell tenants to remove existing AAAA records
          (w6/237), as the bex-domains CLI skill does. */}
      <p className="text-muted-foreground text-sm">
        {t("services.domainDnsAaaaHint")}
      </p>
      {/* The CAA values bex's two CAs need (w21/m618), as Render's page and
          the bex-domains CLI skill give them. */}
      <p className="text-muted-foreground text-sm">
        {t("services.domainDnsCaaHint")}
      </p>
    </div>
  );
}

/** `subject` names what the copy buttons copy for: the domain, plus the edge
 *  address on an apex A row, so no two buttons on a page share a name (w4/482). */
function DnsRecordFieldsRow({
  record,
  subject,
}: {
  record: CustomDomainView["dnsRecord"];
  subject: string;
}) {
  const { t } = useTranslations();
  if (!record) return null;
  const type = record.type;
  return (
    // Proportional tracks keyed off the record panel's own container width so
    // narrow modals and cards stack cleanly instead of splitting into equal
    // thirds that waste space on Type ("CNAME") and clip Target (w3-routine/216).
    <div className="grid grid-cols-1 gap-2 @xl:grid-cols-[5.5rem_minmax(0,1fr)_minmax(0,1.75fr)]">
      <RecordField label={t("services.domainRecordType")} value={type} />
      <RecordField
        label={t("services.domainRecordHost")}
        value={record.name}
        copyControl={
          record.name ? (
            <CopyButton
              value={record.name}
              label={t("services.domainCopyHost", { type, domain: subject })}
              successText={t("services.domainCopied")}
              errorText={t("services.domainCopyError")}
            />
          ) : null
        }
      />
      <RecordField
        label={t("services.domainRecordTarget")}
        value={record.value}
        copyControl={
          record.value ? (
            <CopyTooltipButton
              value={record.value}
              label={t("services.domainCopyTarget", { type, domain: subject })}
              layout="standalone"
              withinOverlay
              errorText={t("services.domainCopyError")}
            />
          ) : null
        }
      />
    </div>
  );
}
/** A labeled, monospace DNS-record field, optionally with a copy button. */
function RecordField({
  label,
  value,
  copyControl,
}: {
  label: string;
  value: string;
  copyControl?: ReactNode;
}) {
  return (
    <div className="min-w-0 space-y-1">
      {/* The copy button's height on every label row, with a button or
          without, so Type, Host and Target labels and boxes share a line. */}
      <div className="flex min-h-8 items-center justify-between gap-2">
        <span className="text-muted-foreground text-xs font-medium">
          {label}
        </span>
        {copyControl}
      </div>
      <div className="bg-background overflow-x-auto rounded-md border px-3 py-2">
        <code className="font-mono text-xs whitespace-pre">{value || "—"}</code>
      </div>
    </div>
  );
}
/** Render's DNS details for one domain ("View DNS details", what a check
 *  that left the domain unverified opens, and the Add dialog's second step):
 *  the records to create, both domains' for a www/apex pair, where
 *  verification and the certificate stand in Render's words, and Close
 *  beside Verify or Retry Verification while a check can help. Until the
 *  domain is verified it carries Render's two steps, the second current. */
function DnsDetailsDialog({
  domain,
  pair,
  verifyAttempted,
  verifying,
  busy,
  onVerify,
  onClose,
}: {
  domain: CustomDomainView;
  /** The www/apex pair whose two records Render lists together, `www.`
   *  first, or null for the domain's own record alone. */
  pair: [CustomDomainView, CustomDomainView] | null;
  verifyAttempted: ReadonlySet<string>;
  /** The domain a check is running on, if any. */
  verifying: string | null;
  busy: boolean;
  onVerify: (targets: CustomDomainView[]) => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const verifyActionOf = (d: CustomDomainView) =>
    domainVerifyAction(
      domainDnsStatus(d, verifyAttempted.has(d.name)),
      domainCertificateStatus(d),
    );
  const dns = domainDnsStatus(domain, verifyAttempted.has(domain.name));
  const certificate = domainCertificateStatus(domain);
  const verifyAction = verifyActionOf(domain);
  const inView = pair ?? [domain];
  const checking = inView.some((d) => d.name === verifying);
  return (
    <Dialog
      open
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
    >
      <DialogContent
        className="sm:max-w-2xl"
        // Render's verified title has no description; say so to Radix.
        {...(domain.dnsVerified ? { "aria-describedby": undefined } : {})}
      >
        <DialogHeader>
          <DialogTitle>
            {domain.dnsVerified
              ? t("services.domainDnsRecordsTitle")
              : t("services.domainDnsVerifyTitle")}
          </DialogTitle>
          {domain.dnsVerified ? null : (
            <>
              <DialogDescription>
                {t("services.domainDnsVerifyDescription")}
              </DialogDescription>
              <DomainSetupSteps current={2} />
            </>
          )}
        </DialogHeader>
        {pair ? (
          <div className="min-w-0 space-y-4">
            <p className="text-sm">
              {withNodes(
                { www: <code className="font-mono">www</code> },
                (values) =>
                  domain.dnsVerified
                    ? t("services.domainPairRecordsVerified", values)
                    : t("services.domainPairRecords", values),
              )}
            </p>
            <ol className="space-y-4">
              {pair.map((half, i) => (
                <li key={half.name} className="space-y-2">
                  <h3 className="flex min-w-0 items-center gap-2 text-sm font-medium">
                    <span
                      aria-hidden="true"
                      className="flex size-5 shrink-0 items-center justify-center rounded-full border text-xs"
                    >
                      {i + 1}
                    </span>
                    <span className="truncate">{half.name}</span>
                  </h3>
                  <DnsRecordFields domain={half} />
                </li>
              ))}
            </ol>
          </div>
        ) : (
          <DnsRecordFields domain={domain} />
        )}
        <DnsRecordHints />
        <DnsStatusNotice domain={domain} status={dns} />
        {dns === "verified" ? (
          <CertificateStatusNotice domain={domain} status={certificate} />
        ) : null}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t("services.domainClose")}
          </Button>
          {verifyAction ? (
            <PermissionTooltip reason={gate.reason}>
              <Button
                disabled={busy || checking || gate.denied}
                // Render checks a pair's apex first, then its www.
                onClick={() =>
                  onVerify(
                    [...inView]
                      .reverse()
                      .filter((d) => verifyActionOf(d) !== null),
                  )
                }
              >
                {checking ? <Loader2 className="animate-spin" /> : null}
                {verifyAction === "retry"
                  ? t("services.domainRetryVerification")
                  : t("services.domainVerify")}
              </Button>
            </PermissionTooltip>
          ) : null}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Render's Add Custom Domain stepper: "Choose domain name", then "Add DNS
 *  records", the first completed once the domain is added. */
function DomainSetupSteps({ current }: { current: 1 | 2 }) {
  const { t } = useTranslations();
  const steps = [
    t("services.domainStepChooseName"),
    t("services.domainStepAddDns"),
  ];
  return (
    <ol
      aria-label={t("services.domainSetupProgress")}
      className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-2 text-sm"
    >
      {steps.map((title, i) => {
        const step = i + 1;
        const done = step < current;
        const active = step === current;
        return (
          <li
            key={title}
            aria-current={active ? "step" : undefined}
            className="flex items-center gap-2"
          >
            {i > 0 ? (
              <span aria-hidden="true" className="bg-border h-px w-6" />
            ) : null}
            <span
              aria-hidden="true"
              className={cn(
                "flex size-6 shrink-0 items-center justify-center rounded-full border text-xs font-medium",
                active && "border-primary bg-primary text-primary-foreground",
                done && "border-primary text-primary",
              )}
            >
              {done ? <Check className="size-3.5" /> : step}
            </span>
            <span
              className={cn(
                active
                  ? "text-foreground font-medium"
                  : "text-muted-foreground",
              )}
            >
              {title}
              {done ? (
                <span className="sr-only">
                  {" "}
                  ({t("services.domainStepCompleted")})
                </span>
              ) : null}
            </span>
          </li>
        );
      })}
    </ol>
  );
}

type NoticeTone = "warning" | "info" | "success";

/** One of the DNS details' status notices: a toned icon, its lines, and
 *  Render's "Read the docs" where the notice asks the user to act. */
function DomainNotice({
  tone,
  docs,
  children,
}: {
  tone: NoticeTone;
  docs?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  const Icon =
    tone === "warning" ? TriangleAlert : tone === "info" ? Clock : CheckCircle2;
  return (
    <div
      className={cn(
        "flex items-start gap-3 rounded-md border px-4 py-3 text-sm",
        tone === "warning" && "border-amber-500/40 bg-amber-500/5",
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn(
          "mt-0.5 size-4 shrink-0",
          tone === "warning" && "text-amber-600 dark:text-amber-400",
          tone === "info" && "text-muted-foreground",
          tone === "success" && "text-emerald-600 dark:text-emerald-400",
        )}
      />
      <div className="min-w-0 flex-1 space-y-2 break-words">{children}</div>
      {docs ? (
        <Button variant="outline" size="sm" asChild className="shrink-0">
          <a href={CUSTOM_DOMAINS_DOCS_URL} target="_blank" rel="noreferrer">
            {t("services.domainReadDocs")}
          </a>
        </Button>
      ) : null}
    </div>
  );
}

/** Render's "Please check that your DNS records are correct …" with its two
 *  links, then how long DNS takes and that support can help. */
function DnsTroubleshooting() {
  const { t } = useTranslations();
  const docsLink = (label: string, anchor: string) => (
    <a
      href={`${CUSTOM_DOMAINS_DOCS_URL}#${anchor}`}
      target="_blank"
      rel="noreferrer"
      className="font-medium underline underline-offset-2"
    >
      {label}
    </a>
  );
  return (
    <>
      <p>
        {withNodes(
          {
            aaaa: docsLink(
              t("services.domainAaaaRecords"),
              DOMAIN_DOCS_DNS_ANCHOR,
            ),
            caa: docsLink(
              t("services.domainCaaRecords"),
              DOMAIN_DOCS_CAA_ANCHOR,
            ),
          },
          (values) => t("services.domainCheckRecords", values),
        )}
      </p>
      <p>
        {withNodes(
          {
            propagate: docsLink(
              t("services.domainPropagateLink"),
              DOMAIN_DOCS_PROPAGATION_ANCHOR,
            ),
            support: <SupportLink />,
          },
          (values) => t("services.domainPropagationSupport", values),
        )}
      </p>
    </>
  );
}

/** Where DNS verification stands. A failed check also carries bex-api's
 *  verificationReason, the conflicting record it found. */
function DnsStatusNotice({
  domain,
  status,
}: {
  domain: CustomDomainView;
  status: DomainDnsStatus;
}) {
  const { t } = useTranslations();
  const name = { name: <Strong>{domain.name}</Strong> };
  if (status === "error") {
    return (
      <DomainNotice tone="warning" docs>
        <p>
          {withNodes(name, (values) =>
            t("services.domainNotVerifiedNotice", values),
          )}
        </p>
        {domain.verificationReason ? <p>{domain.verificationReason}</p> : null}
        <DnsTroubleshooting />
      </DomainNotice>
    );
  }
  if (status === "pending") {
    return (
      <DomainNotice tone="info" docs>
        <p>
          <Strong>{t("services.domainPropagation")}</Strong>
        </p>
        <p>{t("services.domainReturnAnyTime")}</p>
      </DomainNotice>
    );
  }
  return (
    <DomainNotice tone="success">
      <p>
        {withNodes(name, (values) =>
          t("services.domainVerifiedNotice", values),
        )}
      </p>
    </DomainNotice>
  );
}

/** Where the certificate stands once DNS is verified. A failure also carries
 *  bex-api's certificateReason, cert-manager's own words or the CAA values
 *  to add. */
function CertificateStatusNotice({
  domain,
  status,
}: {
  domain: CustomDomainView;
  status: DomainCertificateStatus;
}) {
  const { t } = useTranslations();
  const name = { name: <Strong>{domain.name}</Strong> };
  if (status === "error") {
    return (
      <DomainNotice tone="warning" docs>
        <p>
          {withNodes(name, (values) =>
            t("services.domainCertFailedNotice", values),
          )}
        </p>
        {domain.certificateReason ? <p>{domain.certificateReason}</p> : null}
        <DnsTroubleshooting />
      </DomainNotice>
    );
  }
  if (status === "issued") {
    return (
      <DomainNotice tone="success" docs>
        <p>
          {withNodes(name, (values) =>
            t("services.domainCertIssuedNotice", values),
          )}
        </p>
      </DomainNotice>
    );
  }
  return (
    <DomainNotice tone="info" docs>
      <p>
        {withNodes(name, (values) =>
          t("services.domainCertIssuingNotice", values),
        )}
      </p>
    </DomainNotice>
  );
}

/** A status in Render's words. Where bex-api says why (a conflicting DNS
 *  record, cert-manager's reason), the badge takes focus and its tooltip
 *  says it. */
function DomainStatusBadge({
  tone,
  label,
  reason,
}: {
  tone: NoticeTone | "waiting";
  label: string;
  reason?: string | null;
}) {
  const icon =
    tone === "success" ? (
      <CheckCircle2 />
    ) : tone === "warning" ? (
      <TriangleAlert />
    ) : tone === "info" ? (
      <Loader2 className="motion-safe:animate-spin" />
    ) : (
      <Clock />
    );
  const badge = (
    <Badge
      variant={tone === "success" ? "success" : "outline"}
      className={cn(
        tone === "warning" &&
          "border-amber-500/40 text-amber-700 dark:text-amber-400",
        (tone === "info" || tone === "waiting") && "text-muted-foreground",
        reason &&
          "cursor-help focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring",
      )}
      // The tooltip's trigger: focusable so keyboard users reach the reason.
      tabIndex={reason ? 0 : undefined}
    >
      {icon} {label}
    </Badge>
  );
  if (!reason) return badge;
  return (
    <Tooltip>
      <TooltipTrigger asChild>{badge}</TooltipTrigger>
      <TooltipContent className="max-w-xs">{reason}</TooltipContent>
    </Tooltip>
  );
}

/** Render's Verified Status: "Waiting for DNS", "Verification Error" or
 *  "Verified". */
function DnsStatusBadge({
  status,
  reason,
}: {
  status: DomainDnsStatus;
  reason: string | null;
}) {
  const { t } = useTranslations();
  if (status === "verified") {
    return (
      <DomainStatusBadge tone="success" label={t("services.domainVerified")} />
    );
  }
  if (status === "error") {
    return (
      <DomainStatusBadge
        tone="warning"
        label={t("services.domainVerificationError")}
        reason={reason}
      />
    );
  }
  return (
    <DomainStatusBadge
      tone="waiting"
      label={t("services.domainWaitingForDns")}
    />
  );
}

/** Render's Certificate Status: "Waiting for Verification", "Certificate
 *  Pending", "Certificate Error" or "Certificate Issued". */
function CertificateStatusBadge({
  status,
  reason,
}: {
  status: DomainCertificateStatus;
  reason: string | null;
}) {
  const { t } = useTranslations();
  switch (status) {
    case "issued":
      return (
        <DomainStatusBadge
          tone="success"
          label={t("services.domainCertIssued")}
        />
      );
    case "error":
      return (
        <DomainStatusBadge
          tone="warning"
          label={t("services.domainCertError")}
          reason={reason}
        />
      );
    case "pending":
      return (
        <DomainStatusBadge
          tone="info"
          label={t("services.domainCertPending")}
          reason={reason}
        />
      );
    default:
      return (
        <DomainStatusBadge
          tone="waiting"
          label={t("services.domainWaitingForVerification")}
        />
      );
  }
}

/** The "Add Custom Domain" affordance: a button that opens Render's first
 *  step, "Choose domain name", with the www/apex redirect the add will create
 *  previewed before submit. A successful add closes it and hands the new
 *  domain to `onAdded`, whose DNS details are Render's second step. */
function AddDomainButton({
  addDomain,
  addError,
  clearAddError,
  disabled,
  limit,
  onAdded,
}: {
  addDomain: (name: string) => Promise<AddedDomain | null>;
  /** The server's reason the last add failed, shown inline (persistent) so the
   *  user learns *why* while the dialog stays open — null when none. */
  addError: AddDomainError | null;
  clearAddError: () => void;
  disabled: boolean;
  /** Set once the plan's custom domains are all used: the dialog says what
   *  this one will cost (Render's Additional Charges). */
  limit: CustomDomainLimit | null;
  /** Called with the added domain's name. */
  onAdded: (name: string) => void;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [invalid, setInvalid] = useState<DomainNameError | null>(null);
  // Render previews the redirect once typing pauses for half a second.
  const preview = domainRedirectPreview(useDebounce(name, 500));

  function reset() {
    setName("");
    setInvalid(null);
    clearAddError();
    setOpen(false);
  }

  async function submit() {
    const reason = domainNameError(name);
    if (reason) {
      setInvalid(reason);
      return;
    }
    // `disabled` (the hook's busy flag) gates the button while the write is in
    // flight, so no separate saving state is needed. The name goes as the
    // server stores it: trimmed, without a trailing dot.
    const result = await addDomain(normalizedDomainName(name));
    if (!result) return;
    reset();
    onAdded(result.primary.name);
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) reset();
      }}
    >
      <PermissionTooltip reason={gate.reason}>
        <Button
          variant="outline"
          size="sm"
          disabled={disabled || gate.denied}
          onClick={() => setOpen(true)}
        >
          <Plus /> {t("services.domainAdd")}
        </Button>
      </PermissionTooltip>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("services.domainDnsVerifyTitle")}</DialogTitle>
          <DialogDescription>
            {t("services.domainDnsVerifyDescription")}
          </DialogDescription>
          <DomainSetupSteps current={1} />
        </DialogHeader>
        <div className="grid gap-2">
          <Label htmlFor="custom-domain-name">
            {t("services.domainNameLabel")}
          </Label>
          <Input
            id="custom-domain-name"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setInvalid(null);
              clearAddError();
            }}
            placeholder={t("services.domainPlaceholder")}
            className="font-mono"
            aria-invalid={invalid !== null || !!addError}
            aria-describedby={
              invalid !== null
                ? "custom-domain-invalid"
                : addError
                  ? "custom-domain-error"
                  : undefined
            }
            autoFocus
            onKeyDown={(e) => {
              if (e.key === "Enter") void submit();
            }}
          />
          {invalid ? (
            <p
              id="custom-domain-invalid"
              role="alert"
              className="text-destructive text-xs"
            >
              {invalid === "required"
                ? t("services.domainRequired")
                : t("services.domainInvalid")}
            </p>
          ) : null}
          {/* Render's live line, with room kept for it so the dialog does
              not jump as it comes and goes. */}
          <div role="status" aria-atomic="true" className="min-h-5">
            {preview ? <RedirectPreview {...preview} /> : null}
          </div>
          {addError ? (
            <p
              id="custom-domain-error"
              role="alert"
              className="text-destructive text-xs"
            >
              <AddDomainRefusal refusal={addError} />
            </p>
          ) : null}
        </div>
        {limit ? <AdditionalCharges limit={limit} /> : null}
        <DialogFooter>
          <Button variant="ghost" onClick={reset}>
            {t("services.domainCancel")}
          </Button>
          <Button
            disabled={disabled || gate.denied}
            onClick={() => void submit()}
          >
            {t("services.domainAddButton")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Render's "Render will redirect <from> to <to>", with bex for Render. */
function RedirectPreview({ from, to }: { from: string; to: string }) {
  const { t } = useTranslations();
  const name = (value: string) => (
    <code className="bg-muted rounded px-1 font-mono text-xs">{value}</code>
  );
  return (
    <p className="text-muted-foreground text-sm">
      {withNodes(
        {
          redirect: (
            <a
              href={`${CUSTOM_DOMAINS_DOCS_URL}#${DOMAIN_DOCS_PAIRING_ANCHOR}`}
              target="_blank"
              rel="noreferrer"
              className="underline underline-offset-2"
            >
              {t("services.domainRedirectLink")}
            </a>
          ),
          from: name(from),
          to: name(to),
        },
        (values) => t("services.domainRedirectPreview", values),
      )}
    </p>
  );
}

/** Why the add was refused: the service holding the domain, or the line to
 *  show, followed by the Billing link when billing refused it (w33/m919). */
function AddDomainRefusal({ refusal }: { refusal: AddDomainError }) {
  if ("holder" in refusal) return <DomainHeldBy holder={refusal.holder} />;
  return (
    <>
      {refusal.message}
      {refusal.billing && (
        <>
          {" "}
          <PlanBillingLink />
        </>
      )}
    </>
  );
}

/** Render's line for a domain another service in the workspace holds: "This
 *  domain is already in use on <service>. Please delete it from that service
 *  and try again.", the service linked to its page (w2/099). */
function DomainHeldBy({ holder }: { holder: DomainHolder }) {
  const { t } = useTranslations();
  const [before, after = ""] = t("services.domainAddConflictHolder", {
    service: SLOT,
  }).split(SLOT);
  return (
    <>
      {before}
      <Link
        to="/services/$serviceId"
        params={{ serviceId: holder.serviceId }}
        className="font-medium underline underline-offset-2"
      >
        {shownName(holder.serviceName, holder.serviceId)}
      </Link>
      {after}
    </>
  );
}

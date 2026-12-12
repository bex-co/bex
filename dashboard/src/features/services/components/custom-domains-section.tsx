import { useCallback, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  Plus,
  Globe,
  MoreHorizontal,
  Trash2,
  CheckCircle2,
  Clock,
  ExternalLink,
  FileText,
  Loader2,
  RefreshCw,
  TriangleAlert,
} from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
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
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { Badge } from "@/common/components/ui/badge";
import { Skeleton } from "@/common/components/ui/skeleton";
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
import { PanelCenteredState } from "@/common/components/panel-states";
import { PlanBillingLink } from "@/common/components/plan-billing-link";
import { useTranslations } from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { cn } from "@/common/lib/utils/utils";
import { PermissionMenuItem } from "@/features/capabilities/components/permission-menu-item";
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
  normalizedDomainName,
  type DomainNameError,
} from "@/features/services/lib/custom-domain-name";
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
 * place of the Add button (w4/m967).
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
  const { domains, loading, error, refetch } = useCustomDomains(serviceId);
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

  const verify = useCallback(
    async (domain: CustomDomainView) => {
      setVerifying(domain.name);
      const fresh = await verifyDomain(domain);
      setVerifying(null);
      if (!fresh) return;
      setVerifyAttempted((names) =>
        names.has(domain.name) ? names : new Set(names).add(domain.name),
      );
      if (domain.dnsVerified) return;
      // As on Render: a check that verified the domain closes its DNS
      // details, and one that left it unverified opens them.
      if (fresh.dnsVerified) setDnsDetailsName(null);
      else setDnsDetailsName((open) => open ?? domain.name);
    },
    [verifyDomain],
  );

  const initialLoading = loading && domains.length === 0 && !error;

  return (
    <Card>
      {/* A phone stacks the action under the copy; beside it, "Add Custom
          Domain" left the title and description a third of the card. */}
      <CardHeader className="max-sm:has-data-[slot=card-action]:grid-cols-1">
        <div>
          <CardTitle>{t("services.domainsTitle")}</CardTitle>
          <CardDescription className="mt-1.5">
            {t("services.domainsDescription")}
          </CardDescription>
        </div>
        <CardAction className="max-sm:col-start-1 max-sm:row-span-1 max-sm:row-start-2 max-sm:mt-2 max-sm:justify-self-start">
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
            />
          )}
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-6">
        {error ? (
          // Render's warning when the list cannot be read.
          <p role="alert" className="flex items-start gap-2 text-sm">
            <TriangleAlert
              aria-hidden="true"
              className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
            />
            {t("services.domainsLoadError")}
          </p>
        ) : initialLoading ? (
          <TableSkeleton />
        ) : domains.length === 0 ? (
          <PanelCenteredState
            icon={<Globe />}
            title={t("services.domainsEmptyTitle")}
            body={t("services.domainsEmptyBody")}
          />
        ) : (
          // A phone reads each domain as a block, not a table it has to
          // scroll sideways: the name takes the first line, its two
          // statuses and actions the second. The column heads stay for
          // assistive tech.
          <Table className="max-lg:block max-lg:[&_tbody]:block max-lg:[&_td]:block max-lg:[&_td]:whitespace-normal max-lg:[&_thead]:sr-only max-lg:[&_tr]:flex max-lg:[&_tr]:flex-wrap max-lg:[&_tr]:items-center">
            <TableHeader>
              <TableRow>
                <TableHead>{t("services.domainColName")}</TableHead>
                <TableHead>{t("services.domainColVerified")}</TableHead>
                <TableHead>{t("services.domainColCertificate")}</TableHead>
                <TableHead className="sr-only text-right">
                  {t("services.domainColActions")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {domains.map((domain) => (
                <CustomDomainRow
                  key={domain.name}
                  domain={domain}
                  sibling={pairedSibling(domain, domains)}
                  verifyAttempted={verifyAttempted.has(domain.name)}
                  verifying={verifying === domain.name}
                  onVerify={verify}
                  onViewDnsDetails={setDnsDetailsName}
                  onDelete={deleteDomain}
                  busy={busy}
                />
              ))}
            </TableBody>
          </Table>
        )}
        {dnsDetails ? (
          <DnsDetailsDialog
            domain={dnsDetails}
            verifyAttempted={verifyAttempted.has(dnsDetails.name)}
            verifying={verifying === dnsDetails.name}
            busy={busy}
            onVerify={() => void verify(dnsDetails)}
            onClose={() => setDnsDetailsName(null)}
          />
        ) : null}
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
        {domain.redirectForName && (
          <p className="text-muted-foreground text-xs font-normal">
            {t("services.domainRedirectsTo", {
              canonical: domain.redirectForName,
            })}
          </p>
        )}
        {!domain.redirectForName &&
          sibling?.redirectForName === domain.name && (
            <p className="text-muted-foreground text-xs font-normal">
              {t("services.domainRedirectsHere", { sibling: sibling.name })}
            </p>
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
        t("services.domainRemoveVerifyingSupport"),
        t("services.domainRemoveVerifyingDelay"),
        withNodes(name, (values) =>
          t("services.domainRemoveConfirmNamed", values),
        ),
      ]
    : !domain.certificateVerified
      ? [
          t("services.domainRemoveIssuingSupport"),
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
 *  Shared by the DNS details and the post-add dialog so the two can't drift. */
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
/** Render's DNS details for one domain ("View DNS details", and what a check
 *  that left the domain unverified opens): the records to create, where
 *  verification and the certificate stand in Render's words, and Close
 *  beside Verify or Retry Verification while a check can help. */
function DnsDetailsDialog({
  domain,
  verifyAttempted,
  verifying,
  busy,
  onVerify,
  onClose,
}: {
  domain: CustomDomainView;
  verifyAttempted: boolean;
  verifying: boolean;
  busy: boolean;
  onVerify: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const dns = domainDnsStatus(domain, verifyAttempted);
  const certificate = domainCertificateStatus(domain);
  const verifyAction = domainVerifyAction(dns, certificate);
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
            <DialogDescription>
              {t("services.domainDnsVerifyDescription")}
            </DialogDescription>
          )}
        </DialogHeader>
        <DnsRecordFields domain={domain} />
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
                disabled={busy || verifying || gate.denied}
                onClick={onVerify}
              >
                {verifying ? <Loader2 className="animate-spin" /> : null}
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
  const docsLink = (label: string) => (
    <a
      href={CUSTOM_DOMAINS_DOCS_URL}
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
            aaaa: docsLink(t("services.domainAaaaRecords")),
            caa: docsLink(t("services.domainCaaRecords")),
          },
          (values) => t("services.domainCheckRecords", values),
        )}
      </p>
      <p>{t("services.domainPropagationSupport")}</p>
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

/** The "Add Custom Domain" affordance: a button that opens an FQDN-input dialog,
 *  then — on a successful add — swaps to the DNS record(s) the tenant must
 *  create: just the domain they typed, or both halves of a www<->apex pair
 *  bex auto-added alongside it (w6/m23). */
function AddDomainButton({
  addDomain,
  addError,
  clearAddError,
  disabled,
  limit,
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
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const [invalid, setInvalid] = useState<DomainNameError | null>(null);
  // The just-added domain (+ auto-paired sibling, if any): on success the dialog
  // swaps the input for the DNS record(s) so the tenant sees exactly what to
  // create without hunting for the new row(s).
  const [added, setAdded] = useState<AddedDomain | null>(null);

  function reset() {
    setName("");
    setInvalid(null);
    setAdded(null);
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
    if (result) setAdded(result);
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
      <DialogContent className={added ? "sm:max-w-2xl" : undefined}>
        {added ? (
          <>
            <DialogHeader>
              <DialogTitle>{t("services.domainAddedTitle")}</DialogTitle>
              <DialogDescription>
                {t("services.domainAddedDescription")}
              </DialogDescription>
            </DialogHeader>
            <DnsRecordFields domain={added.primary} />
            {added.sibling && (
              <>
                <Separator />
                <p className="text-sm font-medium">
                  {t("services.domainPairedDnsTitle", {
                    sibling: added.sibling.name,
                    canonical: added.primary.name,
                  })}
                </p>
                <DnsRecordFields domain={added.sibling} />
              </>
            )}
            <DialogFooter>
              <Button onClick={reset}>{t("services.domainDone")}</Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle>{t("services.domainAddTitle")}</DialogTitle>
              <DialogDescription>
                {t("services.domainAddDescription")}
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="custom-domain-name">
                {t("services.domainColName")}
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
                  {t("services.domainInvalid")}
                </p>
              ) : addError ? (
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
          </>
        )}
      </DialogContent>
    </Dialog>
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
        {holder.serviceName}
      </Link>
      {after}
    </>
  );
}

function TableSkeleton() {
  return (
    <div className="space-y-2">
      {[0, 1].map((i) => (
        <div key={i} className="flex items-center gap-4">
          <Skeleton className="h-6 flex-1" />
          <Skeleton className="h-6 w-24" />
          <Skeleton className="h-6 w-24" />
        </div>
      ))}
    </div>
  );
}

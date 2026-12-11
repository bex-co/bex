import { useCallback, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  Plus,
  Globe,
  MoreHorizontal,
  Trash2,
  CheckCircle2,
  Clock,
  AlertTriangle,
  ExternalLink,
  ChevronDown,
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
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Separator } from "@/common/components/ui/separator";
import { CopyButton } from "@/common/components/copy-button";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { PanelCenteredState } from "@/common/components/panel-states";
import { PlanBillingLink } from "@/common/components/plan-billing-link";
import { useTranslations } from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";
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
  CustomDomainsUsageBanner,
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

// The custom-domains table has four columns (Name, Verified, Certificate, Actions);
// the DNS-instructions detail row spans all of them.
const COLUMN_COUNT = 4;

/**
 * The Custom Domains section of the service Settings tab (Render dashboard shape,
 * captured live 2026-07-09 + DNS instructions w5/m10): a table of domains with
 * Verified/Certificate status, an "Add Custom Domain" dialog, a per-row delete, and
 * — for each domain — the DNS record to create (CNAME/ALIAS → the app's platform
 * host) with copy buttons and a "Re-check" action. All over bex-api's custom-domains
 * GraphQL (docs/ADR006-bex-api.md), a veneer over App.spec.hosts[]. With the
 * service's workspace (`ownerId`) it also shows, as Render's does, the plan's
 * custom domains once all are used, the Add dialog's Additional Charges, and
 * why an add would be refused in place of the Add button (w4/m967).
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
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("services.domainsErrorTitle")}
            body={t("services.domainsErrorBody")}
          />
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
          // statuses and actions the second, and the DNS panel the card's
          // full width. The column heads stay for assistive tech.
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
                  onDelete={deleteDomain}
                  onVerify={verifyDomain}
                  busy={busy}
                />
              ))}
            </TableBody>
          </Table>
        )}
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

/** One domain row: the FQDN as an external link, the two status badges, a DNS-setup
 *  disclosure toggle + kebab menu, and (when expanded) the DNS-instructions panel.
 *  `sibling` is the www<->apex domain bex auto-paired alongside this one (w6/m23,
 *  null if this domain wasn't part of an auto-pair) — surfaced as a small note so a
 *  tenant who only typed one hostname understands where the second row came from. */
function CustomDomainRow({
  domain,
  sibling,
  onDelete,
  onVerify,
  busy,
}: {
  domain: CustomDomainView;
  sibling: CustomDomainView | null;
  onDelete: (name: string, sibling?: string) => Promise<boolean>;
  onVerify: (name: string) => Promise<CustomDomainView | null>;
  busy: boolean;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  const [confirming, setConfirming] = useState(false);
  // Unverified DNS or TLS still needs action/visibility, so open it by default.
  const [open, setOpen] = useState(
    () => !domain.dnsVerified || !domain.certificateVerified,
  );
  let deleteDescription = t("services.domainDeleteConfirmBody");
  if (!domain.dnsVerified) {
    // An unverified claim was never routed and never got a certificate: deleting
    // it removes nothing that was serving (w4/142).
    // Deleting only a generated sibling keeps its canonical claim (ADR005
    // § www ↔ apex pairing), pending or not (w4/539).
    if (!sibling) {
      deleteDescription = t("services.domainDeletePendingConfirmBody", {
        name: domain.name,
      });
    } else if (domain.redirectForName) {
      deleteDescription = t(
        "services.domainDeletePendingGeneratedConfirmBody",
        {
          name: domain.name,
          canonical: sibling.name,
        },
      );
    } else {
      deleteDescription = t("services.domainDeletePendingPairConfirmBody", {
        name: domain.name,
        sibling: sibling.name,
      });
    }
  } else if (sibling) {
    if (domain.redirectForName) {
      deleteDescription = t("services.domainDeleteGeneratedConfirmBody", {
        name: domain.name,
        canonical: sibling.name,
      });
    } else {
      deleteDescription = t("services.domainDeletePairConfirmBody", {
        name: domain.name,
        sibling: sibling.name,
      });
    }
  }

  return (
    <>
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
            the name and its actions, each named by its column: two bare
            "Pending" chips side by side said nothing. */}
        <TableCell className="max-lg:order-2 max-lg:basis-full max-lg:py-1">
          <span className="text-muted-foreground mr-1.5 text-xs lg:hidden">
            {t("services.domainColVerified")}
          </span>
          <StatusBadge
            ok={domain.dnsVerified}
            okLabel={t("services.domainVerified")}
            pendingLabel={t("services.domainPending")}
          />
        </TableCell>
        <TableCell className="max-lg:order-2 max-lg:basis-full max-lg:py-1">
          <span className="text-muted-foreground mr-1.5 text-xs lg:hidden">
            {t("services.domainColCertificate")}
          </span>
          <CertificateStatusBadge
            verified={domain.certificateVerified}
            active={domain.active}
          />
        </TableCell>
        <TableCell className="text-right whitespace-nowrap max-lg:order-1 max-lg:flex max-lg:shrink-0 max-lg:items-center max-lg:justify-end max-lg:pb-0">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-expanded={open}
            aria-label={t("services.domainDnsToggle", { domain: domain.name })}
            onClick={() => setOpen((o) => !o)}
          >
            <ChevronDown
              className={`transition-transform ${open ? "rotate-180" : ""}`}
            />
          </Button>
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
              <PermissionMenuItem
                variant="destructive"
                disabled={busy || gate.denied}
                permissionReason={gate.reason}
                onSelect={() => setConfirming(true)}
              >
                <Trash2 /> {t("services.domainDelete")}
              </PermissionMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>

          <ConfirmDialog
            open={confirming}
            onOpenChange={(o) => !o && setConfirming(false)}
            title={t("services.domainDeleteConfirmTitle", {
              name: domain.name,
            })}
            description={deleteDescription}
            cancelLabel={t("services.domainCancel")}
            confirmLabel={t("services.domainDelete")}
            onConfirm={() => {
              void onDelete(domain.name, sibling?.name);
              setConfirming(false);
            }}
          />
        </TableCell>
      </TableRow>
      {!domain.dnsVerified && domain.verificationReason && (
        <TableRow className="hover:bg-transparent">
          <TableCell colSpan={COLUMN_COUNT} className="max-lg:w-full pt-0">
            <DomainReasonHint
              role="alert"
              label={t("services.domainVerificationBlockedLabel")}
              reason={domain.verificationReason}
            />
          </TableCell>
        </TableRow>
      )}
      {domain.certificateReason && (
        <TableRow className="hover:bg-transparent">
          <TableCell colSpan={COLUMN_COUNT} className="max-lg:w-full pt-0">
            <DomainReasonHint
              label={t("services.domainCertBlockedLabel")}
              reason={domain.certificateReason}
              hint={t("services.domainCertBlockedHint")}
            />
          </TableCell>
        </TableRow>
      )}
      {open && (
        <TableRow className="hover:bg-transparent">
          <TableCell
            colSpan={COLUMN_COUNT}
            className="max-lg:w-full bg-muted/30"
          >
            <DnsInstructions domain={domain} onVerify={onVerify} busy={busy} />
          </TableCell>
        </TableRow>
      )}
    </>
  );
}

/** The apex/subdomain guidance line + the DNS record to create (Type/Host/Target
 *  with copy buttons), or a fallback when the backend couldn't derive the target.
 *  Shared by the per-row panel and the post-add dialog so the two can't drift. */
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

/** The DNS-instructions panel for a domain row: a titled header with a "Re-check"
 *  action, then the shared record fields. */
function DnsInstructions({
  domain,
  onVerify,
  busy,
}: {
  domain: CustomDomainView;
  onVerify: (name: string) => Promise<CustomDomainView | null>;
  busy: boolean;
}) {
  const { t } = useTranslations();
  const gate = useCapabilityGate("canCreate");
  return (
    <div className="space-y-3 py-1">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-sm font-medium">{t("services.domainDnsTitle")}</p>
        <PermissionTooltip reason={gate.reason}>
          <Button
            variant="outline"
            size="sm"
            disabled={busy || gate.denied}
            // Names its domain like the row's other controls (w4/540).
            aria-label={t("services.domainRecheckAria", {
              domain: domain.name,
            })}
            onClick={() => void onVerify(domain.name)}
          >
            <RefreshCw /> {t("services.domainRecheck")}
          </Button>
        </PermissionTooltip>
      </div>
      <DnsRecordFields domain={domain} />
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

/** A status pill: a green check when the state is reached, a muted clock while
 *  it's still pending — mirroring Render's Verified / Certificate columns. */
function StatusBadge({
  ok,
  okLabel,
  pendingLabel,
}: {
  ok: boolean;
  okLabel: string;
  pendingLabel: string;
}) {
  if (ok) {
    return (
      <Badge variant="success">
        <CheckCircle2 /> {okLabel}
      </Badge>
    );
  }
  return (
    <Badge variant="outline" className="text-muted-foreground">
      <Clock /> {pendingLabel}
    </Badge>
  );
}

/** Inline diagnostic callout for a blocked custom domain — either a DNS
 *  verification conflict (conflicting AAAA / extra A records, w22/m831) or a
 *  stalled TLS certificate (cert-manager's reason + ADR005 fix-it text, w3/m85).
 *  `reason` is operational text about the tenant's own DNS; it is interpolated
 *  as a plain string (React escapes it), never as HTML. */
function DomainReasonHint({
  label,
  reason,
  hint,
  role,
}: {
  label: string;
  reason: string;
  hint?: string;
  role?: "alert";
}) {
  return (
    <div
      role={role}
      className="text-muted-foreground flex items-start gap-2 text-xs"
    >
      <TriangleAlert
        aria-hidden="true"
        className="mt-0.5 size-3.5 shrink-0 text-amber-600 dark:text-amber-400"
      />
      <div className="min-w-0 space-y-1 break-words">
        <p>
          <span className="text-foreground font-medium">{label}</span> {reason}
        </p>
        {hint && <p>{hint}</p>}
      </div>
    </div>
  );
}

function CertificateStatusBadge({
  verified,
  active,
}: {
  verified: boolean;
  active: boolean;
}) {
  const { t } = useTranslations();
  if (active) {
    return (
      <Badge variant="success">
        <CheckCircle2 /> {t("services.domainCertActive")}
      </Badge>
    );
  }
  if (verified) {
    return (
      <Badge variant="secondary">
        <CheckCircle2 /> {t("services.domainVerified")}
      </Badge>
    );
  }
  return (
    <Badge variant="outline" className="text-muted-foreground">
      <Clock /> {t("services.domainPending")}
    </Badge>
  );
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

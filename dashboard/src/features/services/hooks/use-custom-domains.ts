import { useCallback, useState } from "react";
import { useQuery, useMutation } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { toast } from "sonner";
import {
  CustomDomainsDocument,
  AddCustomDomainDocument,
  DeleteCustomDomainDocument,
  VerifyCustomDomainDocument,
  type CustomDomainFieldsFragment,
} from "@/graphql/definitions";
import {
  graphQLErrorExtensions,
  hasGraphQLErrorCode,
  isNotFoundError,
  isPaymentRequiredError,
  mutationErrorMessage,
  refusalReason,
  relayableReason,
  failureTitle,
} from "@/common/lib/graphql-error";
import {
  RESOURCE_POLL_INTERVAL_MS,
  skipPollWhenHidden,
} from "@/common/lib/polling";
import { useTranslations } from "@/common/hooks/use-translations";
import { usePaymentRequiredGate } from "@/features/usage/context/payment-required-context";
import { isPaymentOnboardingCancelled } from "@/features/usage/context/payment-required-error";
import {
  pairedSibling,
  type CustomDomainView,
} from "@/features/services/types";

// Managed custom domains are durable claims. Unverified claims are
// intentionally absent from App.spec.host(s); once the traffic DNS record
// points at the service, verification (automatic sweep or manual re-check)
// promotes them, after which the operator converges routing and TLS.

type RawDomain = CustomDomainFieldsFragment | null;

function mapDNSRecord(
  record: CustomDomainFieldsFragment["dnsRecord"],
): CustomDomainView["dnsRecord"] {
  return record
    ? {
        type: record.type ?? "",
        name: record.name ?? "",
        value: record.value ?? "",
      }
    : null;
}

function mapDomain(
  d: CustomDomainFieldsFragment & { name: string },
): CustomDomainView {
  return {
    name: d.name,
    domainType: d.domainType ?? "subdomain",
    dnsVerified: d.verificationStatus === "verified",
    verificationReason: d.verificationReason ?? null,
    certificateVerified: d.certificateStatus === "verified",
    redirectForName: d.redirectForName,
    certificateReason: d.certificateReason ?? null,
    dnsRecord: mapDNSRecord(d.dnsRecord),
    challengeRecord: mapDNSRecord(d.challengeRecord),
    edgeAddresses: (d.edgeAddresses ?? []).filter(
      (addr): addr is string => addr != null,
    ),
  };
}

function mapDomains(
  raw: Array<RawDomain> | null | undefined,
): CustomDomainView[] {
  return (raw ?? [])
    .filter(
      (d): d is CustomDomainFieldsFragment & { name: string } =>
        d?.name != null,
    )
    .map(mapDomain);
}

// mapRaw maps a single mutation result (add/verify return one domain or null) to a
// view, or null when the domain/name is absent — the shared shape both write verbs use.
function mapRaw(raw: RawDomain): CustomDomainView | null {
  return raw?.name
    ? mapDomain(raw as CustomDomainFieldsFragment & { name: string })
    : null;
}

/** The service in the caller's own workspace that already holds a domain. */
export interface DomainHolder {
  serviceId: string;
  serviceName: string;
}

/** Why the last add was refused: the service holding the domain, which the
 *  dialog links as Render's does, or a line to show as is — followed by a
 *  link to the Billing page when billing refused it (w33/m919). */
export type AddDomainError =
  { holder: DomainHolder } | { message: string; billing?: boolean };

// domainHolder reads the holder bex-api names under a refused add's
// extensions.domainConflict {serviceId, serviceName, userFacingTypeSlug}
// (w2/095), which Render's Add Custom Domain dialog links; null when the
// refusal names none, as for a holder in another workspace.
function domainHolder(conflict: unknown): DomainHolder | null {
  if (!conflict || typeof conflict !== "object") return null;
  const { serviceId, serviceName } = conflict as Record<string, unknown>;
  return typeof serviceId === "string" &&
    serviceId !== "" &&
    typeof serviceName === "string" &&
    serviceName !== ""
    ? { serviceId, serviceName }
    : null;
}

// classifyAddError turns a failed add into what to show the user, so the dialog
// tells them *why* the add was refused rather than a generic failure. A host
// another service serves (409 CUSTOM_DOMAIN_IN_USE, Render's "already exists
// on another site", whose errorCode is Render's domain_name_conflict, w2/095)
// returns its `holder` when bex-api names one, which the dialog links as
// Render's does (w2/099). The refusals with their own localized line are keyed
// on bex-api's codes (w5/m118), never its English: that host with no holder
// named, a reserved platform host (400 CUSTOM_DOMAIN_RESERVED), and the
// service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST,
// w4/558). Every other refusal falls through to the server's own
// reason (shared `refusalReason`), e.g. "wildcard hostnames are not allowed",
// so a rejection the UI doesn't special-case is still explained instead of
// collapsing to "Couldn't add {name}". A workspace under billing enforcement
// (409 BILLING_ENFORCED, w33/m919) keeps the server's reason and is marked
// `billing`, so the dialog links the Billing page where it is settled. `key`
// resolves through t(), `detail` is the server's own text. Exported for unit
// testing the classification.
export function classifyAddError(error: unknown): {
  holder?: DomainHolder;
  key?: string;
  detail?: string;
  billing?: boolean;
} {
  const conflict = graphQLErrorExtensions(error, "domain_name_conflict");
  if (conflict) {
    const holder = domainHolder(conflict["domainConflict"]);
    return holder ? { holder } : { key: "services.domainAddConflict" };
  }
  if (hasGraphQLErrorCode(error, "CUSTOM_DOMAIN_RESERVED"))
    return { key: "services.domainAddReserved" };
  if (hasGraphQLErrorCode(error, "CUSTOM_DOMAIN_OWN_PLATFORM_HOST"))
    return { key: "services.domainAddOwnPlatformHost" };
  // The shared payment flow asked for a card and the user left it, or none
  // was mounted to ask: say why the add needs one (w33/m919).
  if (isPaymentOnboardingCancelled(error) || isPaymentRequiredError(error))
    return { key: "services.domainAddPaymentRequired", billing: true };
  const detail = refusalReason(error);
  const reason = detail ? { detail } : {};
  return hasGraphQLErrorCode(error, "BILLING_ENFORCED")
    ? { ...reason, billing: true }
    : reason;
}

export interface UseCustomDomainsResult {
  domains: CustomDomainView[];
  loading: boolean;
  error: Error | undefined;
  /** What is shown is older than a refresh that failed (`useKeptAnswer`). */
  stale: boolean;
  /** Re-run the query, resolving to the fresh domain list. */
  refetch: () => Promise<CustomDomainView[]>;
}

/**
 * Reads a service's custom domains (`customDomains(id)`), mapping bex-api's
 * Render-shaped domain objects onto the normalized CustomDomainView. Presentation
 * only — the same shared Core the REST/MCP surfaces use.
 */
export function useCustomDomains(serviceId: string): UseCustomDomainsResult {
  const { data, loading, error, stale, refetch } = useKeptAnswer(
    useQuery(CustomDomainsDocument, {
      variables: { id: serviceId },
      fetchPolicy: "cache-and-network",
      errorPolicy: "none",
      pollInterval: RESOURCE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
    }),
  );

  const refetchDomains = useCallback(async () => {
    const res = await refetch();
    return mapDomains(res.data?.customDomains);
  }, [refetch]);

  return {
    domains: mapDomains(data?.customDomains),
    loading,
    error,
    stale,
    refetch: refetchDomains,
  };
}

/** The result of a successful add: the domain the tenant asked for, plus its
 *  www<->apex auto-paired sibling (w6/m23) when one was added alongside it. */
export interface AddedDomain {
  primary: CustomDomainView;
  sibling: CustomDomainView | null;
}

export interface UseCustomDomainMutationsResult {
  /** Add a custom domain; resolves to the created domain (with its DNS record) —
   *  and its auto-paired sibling, if any — on success so the caller can show the
   *  DNS instructions for both immediately, or null on error. On error `addError`
   *  is set with the server's reason so the dialog can show it inline. */
  addDomain: (name: string) => Promise<AddedDomain | null>;
  /** The reason the last add was refused, for persistent inline display in the
   *  add dialog (a transient toast alone vanishes before the user reads it and
   *  leaves the dialog looking like nothing happened). Null when the last add
   *  succeeded or none has run. */
  addError: AddDomainError | null;
  /** Clear `addError` (on input change and when the dialog closes). */
  clearAddError: () => void;
  /** Remove a custom domain; resolves true on success. */
  deleteDomain: (name: string, sibling?: string) => Promise<boolean>;
  /** Check a domain's DNS now, or ask again for the certificate of one
   *  already verified; resolves to the fresh domain, or null on error. */
  verifyDomain: (
    domain: Pick<CustomDomainView, "name" | "dnsVerified">,
  ) => Promise<CustomDomainView | null>;
  /** A write is in flight (disable the form/actions while true). */
  busy: boolean;
}

/**
 * Wires the custom-domain write mutations (`addCustomDomain` / `deleteCustomDomain`
 * / `verifyCustomDomain`), refetching the list after each write and toasting the
 * result. Add creates an unverified claim; verify (or the automatic sweep)
 * promotes it once its traffic record points here; delete removes either state.
 */
export function useCustomDomainMutations(
  serviceId: string,
  refetch: () => Promise<CustomDomainView[]>,
): UseCustomDomainMutationsResult {
  const { t } = useTranslations();
  const [addCustomDomain] = useMutation(AddCustomDomainDocument);
  const [deleteCustomDomain] = useMutation(DeleteCustomDomainDocument);
  const [verifyCustomDomain] = useMutation(VerifyCustomDomainDocument);
  const paymentGate = usePaymentRequiredGate();
  const [busy, setBusy] = useState(false);
  const [addError, setAddError] = useState<AddDomainError | null>(null);
  const clearAddError = useCallback(() => setAddError(null), []);

  const addDomain = useCallback(
    async (name: string) => {
      setBusy(true);
      setAddError(null);
      try {
        // A domain past the plan's included ones, while it is charged, asks
        // for a payment method first: the shared flow collects one and
        // retries the add (w33/m919).
        const res = await paymentGate.run(() =>
          addCustomDomain({ variables: { id: serviceId, name } }),
        );
        // refetch() resolves to the freshly-mapped list (UseCustomDomainsResult),
        // so the auto-paired sibling (if any) is looked up from data guaranteed to
        // include it — no race against the parent's next render.
        const fresh = await refetch();
        const primary = mapRaw(res.data?.addCustomDomain ?? null);
        const sibling = primary ? pairedSibling(primary, fresh) : null;
        // Name the domains as saved (lowercased, no trailing dot), and both
        // halves of an auto-pair (w4/618).
        const saved = primary?.name ?? name;
        toast.success(
          sibling
            ? t("services.domainAddPairSuccess", {
                name: saved,
                sibling: sibling.name,
              })
            : t("services.domainAddSuccess", { name: saved }),
          { description: t("services.domainPropagateNote") },
        );
        return primary ? { primary, sibling } : null;
      } catch (e) {
        // Show the reason inline in the still-open dialog (persistent) rather
        // than only a transient toast that vanishes before it's read.
        const { holder, key, detail, billing } = classifyAddError(e);
        setAddError(
          holder
            ? { holder }
            : {
                message: key
                  ? t(key, { name })
                  : (detail ?? t("services.domainAddError", { name })),
                ...(billing && { billing }),
              },
        );
        return null;
      } finally {
        setBusy(false);
      }
    },
    [serviceId, addCustomDomain, paymentGate, refetch, t],
  );

  const deleteDomain = useCallback(
    async (name: string, sibling?: string) => {
      setBusy(true);
      try {
        try {
          await deleteCustomDomain({ variables: { id: serviceId, name } });
        } catch (err) {
          // Already removed, e.g. from another tab: the list catches up and
          // the delete has done what was asked (w4/574).
          if (!isNotFoundError(err)) throw err;
        }
        const fresh = await refetch();
        // A canonical domain takes its auto-paired sibling with it (w4/618).
        const removedSibling =
          sibling && !fresh.some((d) => d.name === sibling) ? sibling : null;
        toast.success(
          removedSibling
            ? t("services.domainDeletePairSuccess", {
                name,
                sibling: removedSibling,
              })
            : t("services.domainDeleteSuccess", { name }),
        );
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("services.domainDeleteError", { name })),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [serviceId, deleteCustomDomain, refetch, t],
  );

  // Render's toasts (w4/m968): "Verified <name>" when the check verified
  // the domain, "Certificate refresh requested for <name>" when it was
  // verified already (a certificate retry, w22/m832), and none when it is
  // still unverified: the caller opens the DNS details instead. A failed
  // call says which of the two it could not do, with bex-api's reason.
  const verifyDomain = useCallback(
    async ({
      name,
      dnsVerified,
    }: Pick<CustomDomainView, "name" | "dnsVerified">) => {
      setBusy(true);
      try {
        const res = await verifyCustomDomain({
          variables: { id: serviceId, name },
        });
        await refetch();
        const view = mapRaw(res.data?.verifyCustomDomain ?? null);
        if (dnsVerified) {
          toast.success(t("services.domainCertRefreshRequested", { name }));
        } else if (view?.dnsVerified) {
          toast.success(t("services.domainVerifySuccess", { name }));
        }
        return view;
      } catch (error) {
        const reason = relayableReason(error);
        toast.warning(
          failureTitle(
            t(
              dnsVerified
                ? "services.domainCertRefreshError"
                : "services.domainVerifyError",
              { name },
            ),
            reason,
          ),
          reason ? { description: reason } : undefined,
        );
        return null;
      } finally {
        setBusy(false);
      }
    },
    [serviceId, verifyCustomDomain, refetch, t],
  );

  return {
    addDomain,
    addError,
    clearAddError,
    deleteDomain,
    verifyDomain,
    busy,
  };
}

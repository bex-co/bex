import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { getActiveI18n } from "@/i18n/request-scope";

/**
 * A GraphQL error's code: the string bex-api writes under `extensions.errorCode`
 * (Render's field), else a string `extensions.code`. bex-api's `code` turns into
 * the error's HTTP status, a number, as Render's is (w2/m879), so every reader
 * takes the code from here and never from `extensions.code` itself
 * (eslint.config.js keeps it so).
 */
export function graphQLErrorCode(
  item: { readonly extensions?: Readonly<Record<string, unknown>> } | undefined,
): string | null {
  const extensions = item?.extensions;
  if (!extensions) return null;
  for (const key of ["errorCode", "code"]) {
    const code = extensions[key];
    if (typeof code === "string") return code;
  }
  return null;
}

/**
 * The first GraphQL error's message, or null for anything else. A transport
 * failure's message ("Failed to fetch") is the browser's own English, names
 * nothing the user can act on, and would show untranslated in every locale, so
 * a caller falls back to its own copy instead. So does bex-api's redacted
 * `INTERNAL` "internal error": a failure, not a refusal (w5/168).
 */
function graphQLErrorMessage(err: unknown): string | null {
  if (!CombinedGraphQLErrors.is(err)) return null;
  const first = err.errors[0];
  if (!first || graphQLErrorCode(first) === "INTERNAL") return null;
  return first.message;
}

/**
 * The server's own explanation for a refused mutation, shaped for display next
 * to the field that caused it: the transport prefixes are stripped ("bad
 * request:" and "conflict:" name an HTTP class, not anything the user can act
 * on) and the first letter is capitalized so it reads as a sentence, unless the
 * reason opens with a field's name, which keeps its spelling (`refusalSentence`).
 *
 * Returns "" when there is no usable message — a transport failure, or the
 * redacted "internal error" — which is a caller's signal to fall back to its
 * own generic copy. Showing the server's reason is what turns "Couldn't add
 * example.com" / "Couldn't invite bob@x.com" into "Wildcard hostnames are not
 * allowed" / "…is already a member" (w1/m81, w1/m82); keep it here so both
 * dialogs strip the same prefixes.
 */
export function refusalReason(err: unknown): string {
  if (isOutcomeUnknownError(err)) return outcomeUnknownMessage();
  return refusalSentence(graphQLErrorMessage(err) ?? "");
}

/**
 * The code of a mutation that ran out of time, at bex-api or in the browser
 * (`createTimeLimitLink`). It may have been committed, so nothing says that it
 * failed, and nothing sends it again by itself.
 */
export const WRITE_OUTCOME_UNKNOWN = "WRITE_OUTCOME_UNKNOWN";

export function isOutcomeUnknownError(err: unknown): boolean {
  return hasGraphQLErrorCode(err, WRITE_OUTCOME_UNKNOWN);
}

/** What such a mutation's error says, in the reader's language. */
export function outcomeUnknownMessage(): string {
  return getActiveI18n().t("common.outcomeUnknown");
}

/**
 * The locale key for a failed write that a surface words itself: `failed`, its
 * own "Couldn't …", unless the write may have gone through.
 */
export function failedWriteKey<K extends string>(
  err: unknown,
  failed: K,
): K | "common.outcomeUnknown" {
  return isOutcomeUnknownError(err) ? "common.outcomeUnknown" : failed;
}

/**
 * The heading over a failed write's message: `title`, unless the message says
 * that the write may have gone through, which "Couldn't …" would contradict.
 */
export function failureTitle(title: string, message: string): string {
  return message === outcomeUnknownMessage()
    ? getActiveI18n().t("common.outcomeUnknownTitle")
    : title;
}

/**
 * A field's name as bex-api spells it: camelCase or a list entry
 * (`healthCheckPath`, `cidrs[0]`). "HealthCheckPath" is no field anywhere
 * (w4/142, w34-routine/599). A dotted word is not taken for one: a hostname
 * opens a refusal too.
 */
const OPENS_WITH_FIELD_NAME = /^[a-z]+(?:[A-Z]|\[\d)/;

/**
 * refusalReason for a refusal that arrived as data rather than as an error:
 * a rollout error beside a write that stood (w4/777).
 */
export function refusalSentence(message: string): string {
  const detail = message.replace(/^(?:bad request|conflict):\s*/i, "").trim();
  if (OPENS_WITH_FIELD_NAME.test(detail)) return detail;
  return detail ? detail.charAt(0).toUpperCase() + detail.slice(1) : "";
}

/** True when bex-api refused the call as an authorization denial (w5/m128). */
export function isForbiddenError(err: unknown): boolean {
  return hasGraphQLErrorCode(err, "FORBIDDEN");
}

/**
 * The org workspace id bex-api attaches to a refused by-id read when the
 * resource belongs to a workspace in one of the caller's organizations
 * (`extensions.joinHint.workspaceId`, w3/158), or null for any other error.
 */
export function joinHintWorkspaceId(err: unknown): string | null {
  const ext = graphQLErrorExtensions(err, "FORBIDDEN");
  if (!ext) return null;
  const hint = ext["joinHint"];
  if (!hint || typeof hint !== "object") return null;
  const workspaceId = (hint as Record<string, unknown>)["workspaceId"];
  return typeof workspaceId === "string" && workspaceId.length > 0
    ? workspaceId
    : null;
}

/** How a read that depends on a backing store bex-api may lack failed. */
export type RefusalKind = "unavailable" | "forbidden" | "generic";

/**
 * Classifies a failed read into the states a panel renders differently: its
 * backing store not wired (bex-api refuses with unavailableCode), an
 * authorization denial, or anything else.
 */
export function classifyRefusal(
  error: unknown,
  unavailableCode: string,
): RefusalKind | null {
  if (!error) return null;
  if (hasGraphQLErrorCode(error, unavailableCode)) return "unavailable";
  if (isForbiddenError(error)) return "forbidden";
  return "generic";
}

/** The code of every GraphQL error in Apollo's combined response. */
export function graphQLErrorCodes(err: unknown): string[] {
  if (!CombinedGraphQLErrors.is(err)) return [];
  return err.errors.flatMap((item) => {
    const code = graphQLErrorCode(item);
    return code === null ? [] : [code];
  });
}

/**
 * A missing resource, decided by bex-api's code rather than its wording
 * (w5/m130): the shared NOT_FOUND, or a feature's own `*_NOT_FOUND`, which
 * always wraps it (core.NewNotFoundError). A transport 404 is not one: bex-api
 * answers a missing resource 200 with errors, so a 404 status is an ingress or
 * proxy failure, which a page retries rather than redirects away from.
 */
export function isNotFoundError(err: unknown): boolean {
  return graphQLErrorCodes(err).some(
    (code) => code === "NOT_FOUND" || code.endsWith("_NOT_FOUND"),
  );
}

/**
 * A missing or malformed sandbox group id on by-id reads (w3-routine/210):
 * bex-api answers non-`sbg-…` ids with Render's `invalid_sandbox_group_id`
 * code, which must stay on the API for Render parity, while the sandbox group
 * detail page treats it as "Sandbox group not found" rather than an outage.
 * Scoped here so mutations keep surfacing `invalid_sandbox_group_id` as a
 * refusal instead of silently treating it as not found.
 */
export function isSandboxGroupNotFoundError(err: unknown): boolean {
  return (
    isNotFoundError(err) || hasGraphQLErrorCode(err, "invalid_sandbox_group_id")
  );
}

/**
 * The workspace-cap refusal's own message, which the create dialogs show as
 * is, or null for any other error (WORKSPACE_RESOURCE_LIMIT, w5/m130).
 */
export function workspaceCapMessage(err: unknown): string | null {
  if (!CombinedGraphQLErrors.is(err)) return null;
  return (
    err.errors.find(
      (item) => graphQLErrorCode(item) === "WORKSPACE_RESOURCE_LIMIT",
    )?.message ?? null
  );
}

/**
 * The one-free-instance refusal's own message (FREE_INSTANCE_LIMIT, w4/m241),
 * or null. No workspace-plan upgrade lifts this limit, so callers show the
 * message without an Upgrade CTA.
 */
export function freeInstanceMessage(err: unknown): string | null {
  if (!CombinedGraphQLErrors.is(err)) return null;
  return (
    err.errors.find((item) => graphQLErrorCode(item) === "FREE_INSTANCE_LIMIT")
      ?.message ?? null
  );
}

/**
 * True when bex-api refused a create or plan change because the workspace's
 * Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED,
 * w4/m725). Its message carries Render's server text, so callers word it with
 * Render's own form sentence instead.
 */
export function isFreeInstanceHoursExhausted(err: unknown): boolean {
  return hasGraphQLErrorCode(err, "FREE_INSTANCE_HOURS_EXHAUSTED");
}

/** True when any GraphQL error in Apollo's combined response has code. */
export function hasGraphQLErrorCode(err: unknown, code: string): boolean {
  return graphQLErrorExtensions(err, code) !== null;
}

/**
 * The extensions of the first GraphQL error carrying code, or null: a coded
 * refusal's params (e.g. `field`) for a caller that words the refusal itself.
 */
export function graphQLErrorExtensions(
  err: unknown,
  code: string,
): Record<string, unknown> | null {
  if (!CombinedGraphQLErrors.is(err)) return null;
  return (
    err.errors.find((item) => graphQLErrorCode(item) === code)?.extensions ??
    null
  );
}

/** The unpaid balance a BILLING_BALANCE_DUE deletion refusal names. */
export interface BillingBalanceDue {
  workspaceId: string;
  /** Amount still due in the currency's minor unit; null when not reported. */
  amountDueCents: number | null;
  currency: string;
  /** Stripe's hosted payment page for the invoice; an https URL on
   *  invoice.stripe.com (or another stripe.com host) only, else null. */
  hostedInvoiceUrl: string | null;
}

/** `url` when it is an https link to a Stripe-hosted page, else null: the
 *  pay link opens in a new tab, so nothing else may ride in the refusal. */
function stripeHostedUrl(url: unknown): string | null {
  if (typeof url !== "string") return null;
  try {
    const parsed = new URL(url);
    const host = parsed.hostname;
    const stripeHost = host === "stripe.com" || host.endsWith(".stripe.com");
    return parsed.protocol === "https:" && stripeHost && !parsed.username
      ? parsed.toString()
      : null;
  } catch {
    return null;
  }
}

/**
 * The unpaid balance when bex-api refused a workspace or account deletion
 * because settling its unbilled usage failed to charge (BILLING_BALANCE_DUE,
 * ADR091 D10.4), or null for any other error.
 */
export function billingBalanceDue(err: unknown): BillingBalanceDue | null {
  const ext = graphQLErrorExtensions(err, "BILLING_BALANCE_DUE");
  if (!ext) return null;
  const url = ext["hostedInvoiceUrl"];
  const amount = ext["amountDueCents"];
  return {
    workspaceId:
      typeof ext["workspaceId"] === "string" ? ext["workspaceId"] : "",
    amountDueCents:
      typeof amount === "number" && Number.isFinite(amount) && amount > 0
        ? amount
        : null,
    currency: typeof ext["currency"] === "string" ? ext["currency"] : "usd",
    hostedInvoiceUrl: stripeHostedUrl(url),
  };
}

/**
 * The reason bex-api refused a card at binding (PAYMENT_METHOD_REJECTED,
 * ADR091 D10.5–D10.6), upper-cased to the GraphQL PaymentMethodRejection
 * enum ("PREPAID_CARD", "UNPAID_BALANCE"), or null for any other error.
 */
export function paymentMethodRejected(err: unknown): string | null {
  const ext = graphQLErrorExtensions(err, "PAYMENT_METHOD_REJECTED");
  if (!ext) return null;
  return typeof ext["reason"] === "string" ? ext["reason"].toUpperCase() : "";
}

/**
 * True when the server shed the request for throttling — the per-caller rate
 * budget (its 429 says Render's `rate_limited`; a sandbox field's own budget
 * says `RATE_LIMITED`) or auth-admission overload (`AUTH_OVERLOADED`, w4/m100).
 * Keyed on the code so copy changes cannot hide it.
 */
export function isThrottledError(err: unknown): boolean {
  return ["rate_limited", "RATE_LIMITED", "AUTH_OVERLOADED"].some((code) =>
    hasGraphQLErrorCode(err, code),
  );
}

/**
 * True when bex-api refused a paid action until the workspace has a payment
 * method. Its `errorCode` is Render's `payment_info_required` (w2/095); bex's
 * own `PAYMENT_REQUIRED` stays in REST bodies and MCP text.
 */
export function isPaymentRequiredError(err: unknown): boolean {
  return hasGraphQLErrorCode(err, "payment_info_required");
}

/**
 * True when a create mutation failed because the name is already taken in
 * scope (a workspace, a project, …) — keyed on the backend's stable
 * code `CONFLICT` (`core.NewConflictError`, w6/m49) rather than
 * matching message text per resource type, so a backend copy change can't
 * silently stop a create-form's conflict handling from firing. Pair with
 * `refusalReason(err)` for the specific, resource-named text to show.
 */
export function isNameConflictError(err: unknown): boolean {
  return hasGraphQLErrorCode(err, "CONFLICT");
}

/**
 * The message for a failed request — a mutation's toast, a read's error
 * panel: the server's own refusal when it answered with one ("schedule must be
 * a valid 5-field cron expression", a name conflict, "total environment
 * variable size limit of 524288 bytes exceeded"), and the caller's generic
 * copy otherwise.
 * Generic is right for a transport failure, which has no answer to relay
 * ("Failed to fetch" names nothing the user can act on; an expired session is a
 * transport 401 the auth link already redirects), for bex-api's redacted
 * "internal error", and for throttling, whose "rate limit exceeded" says
 * nothing that "please try again" doesn't.
 *
 * w6/037 put this contract on `useFieldMutation`; w1/m145 extended it to every
 * mutation catch site, and `mutation-error-toast-invariant.test.ts` keeps a
 * toast that ignores the caught error from coming back.
 */
export function mutationErrorMessage(err: unknown, generic: string): string {
  return relayableReason(err) || generic;
}

/**
 * The server's refusal worth showing, or "" for a transport failure, the
 * redacted "internal error" or throttling: `mutationErrorMessage` without the
 * fallback, for a caller that places the reason itself (a toast description,
 * an inline error slot).
 */
export function relayableReason(err: unknown): string {
  return isThrottledError(err) ? "" : refusalReason(err);
}

/**
 * True when bex-api refused a read or write because the workspace plan does
 * not include `feature` (`PLAN_FEATURE_REQUIRED` with `params.feature`, e.g.
 * `requestLogs`, `auditLogs`, `latencyMetrics`, w8/m138; `requestFilters`, a
 * request metric's host or path, w37/m924). Keyed on the code and feature,
 * never on the message, so a page can show its plan notice in place of a load
 * failure.
 */
export function planFeatureRequired(err: unknown, feature: string): boolean {
  return (
    graphQLErrorExtensions(err, "PLAN_FEATURE_REQUIRED")?.["feature"] ===
    feature
  );
}

/**
 * Extracts PLAN_LIMIT error params from a GraphQL error's extensions field.
 * Returns the structured params when an error carries code "PLAN_LIMIT";
 * returns null for any other error type or code so callers fall through to a
 * generic toast. Keying on the code (not a substring of the message) means
 * backend copy changes have zero effect on whether the plan-limit CTA shows.
 */
export function planLimitExtensions(
  err: unknown,
): { plan: string; limit: number } | null {
  const ext = graphQLErrorExtensions(err, "PLAN_LIMIT");
  if (!ext) return null;
  return {
    plan: String(ext["plan"] ?? ""),
    limit: Number(ext["limit"] ?? 0),
  };
}

/**
 * The entry of the list a request sent that a refusal's `index` names, or
 * undefined when the refusal names none or the list has no such entry. A
 * refusal repeats no value it refused (ADR006, w22/m1215), so a form names a
 * refused entry from what it sent.
 */
export function refusedEntry(
  sent: readonly string[] | null | undefined,
  index: unknown,
): string | undefined {
  return typeof index === "number" && Number.isInteger(index)
    ? sent?.[index]
    : undefined;
}

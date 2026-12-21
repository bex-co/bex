/**
 * Render's Managed OIDC recommendation (w1/m701): which long-lived provider
 * credentials an Environment card holds, ported rule for rule from Render's
 * dashboard (`Sn` and its helpers in the `VariablesActionButtons` chunk, read
 * 2026-12-03; docs/render-artifacts/service-environment-page.md § OIDC
 * recommendation).
 *
 * Everything here runs in the browser on what the editor already holds: a
 * key or file name, and a value only when the member typed or revealed it.
 * Nothing it computes is ever sent anywhere: no request, log line or
 * analytics event carries a value or anything read from one.
 */

/** Render's provider ids (`Qt`), the anchors of its setup page. */
const OIDC_PROVIDERS = ["openai", "anthropic", "aws", "gcp"] as const;
export type OidcProvider = (typeof OIDC_PROVIDERS)[number];

export function isOidcProvider(value: unknown): value is OidcProvider {
  return OIDC_PROVIDERS.some((provider) => provider === value);
}

// Key names, case-insensitive, as Render's.
const OPENAI_KEY = /(?:^|_)OPENAI(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$/i;
const ANTHROPIC_KEY =
  /(?:^|_)(?:ANTHROPIC|CLAUDE)(?:_[A-Z0-9]+)*_(?:KEY|TOKEN|SECRET)$/i;
const ADMIN_KEY = /(?:^|_)ADMIN(?:_|$)/i;
const AZURE_KEY = /(?:^|_)AZURE_/i;
const AWS_KEY = /(?:^|_)AWS_(?:ACCESS_KEY_ID|SECRET_ACCESS_KEY)$/i;
const AWS_SESSION_KEY = /(?:^|_)AWS_SESSION_TOKEN$/i;
const GCP_KEY =
  /(?:^|_)(?:GCP|GOOGLE|GCLOUD)(?:_[A-Z0-9]+)*_(?:CREDENTIALS|SERVICE_ACCOUNT|SERVICE_ACCOUNT_KEY|SA_KEY)(?:_JSON)?$/i;
const GCP_FILE_NAME = /(?:service[-_]?account|gcp|gcloud).*\.json$/i;

// Values, case-sensitive, as Render's.
const ANTHROPIC_VALUE = /^sk-ant-[a-z]+\d{2}-[\w-]{20,}$/;
const OPENAI_VALUE = /^sk-(?:(?:proj|svcacct)-)?[\w-]*T3BlbkFJ[\w-]*$/;
const ADMIN_VALUE = /^sk-(?:admin-|ant-admin)/;
const AWS_VALUE = /^AKIA[0-9A-Z]{16}$/;
const AWS_SESSION_VALUE = /^ASIA[0-9A-Z]{16}$/;
const GCP_TYPE = /"type"\s*:\s*"service_account"/;
const GCP_PRIVATE_KEY = /"private_key"\s*:/;
const OTHER_VALUE = /^(?:sk-or-|gsk_)/;

/** A Google Cloud service account's JSON key (`_n`). */
function isServiceAccountJson(text: string): boolean {
  return GCP_TYPE.test(text) && GCP_PRIVATE_KEY.test(text);
}

/**
 * A value's class (`vn`), checked in Render's order: an admin key, a
 * temporary AWS key, an OpenRouter or Groq key are another provider's, so
 * they hide the key name's guess.
 */
function valueClass(value: string): OidcProvider | "other" | null {
  if (ADMIN_VALUE.test(value)) return "other";
  if (ANTHROPIC_VALUE.test(value)) return "anthropic";
  if (OPENAI_VALUE.test(value)) return "openai";
  if (AWS_VALUE.test(value)) return "aws";
  if (AWS_SESSION_VALUE.test(value)) return "other";
  if (isServiceAccountJson(value)) return "gcp";
  if (OTHER_VALUE.test(value)) return "other";
  return null;
}

/** A key name's provider (`yn`): never an Azure key or an admin key. */
function keyProvider(key: string): OidcProvider | null {
  if (AZURE_KEY.test(key)) return null;
  const admin = ADMIN_KEY.test(key);
  if (OPENAI_KEY.test(key)) return admin ? null : "openai";
  if (ANTHROPIC_KEY.test(key)) return admin ? null : "anthropic";
  if (AWS_KEY.test(key)) return "aws";
  if (GCP_KEY.test(key)) return "gcp";
  return null;
}

/** A variable's provider (`bn`): its value's class beats its key name. */
function variableProvider(
  key: string | null,
  value: string | null,
): OidcProvider | null {
  const byValue = valueClass(value?.trim() ?? "");
  if (byValue === "other") return null;
  return byValue ?? keyProvider(key?.trim() ?? "");
}

/** A secret file's provider (`xn`): a service account's JSON key, by its contents or its name. */
function secretFileProvider(
  name: string | null,
  content: string | null,
): OidcProvider | null {
  return (content && isServiceAccountJson(content)) ||
    GCP_FILE_NAME.test(name?.trim() ?? "")
    ? "gcp"
    : null;
}

/**
 * One row of an Environment card: a variable's key and value, or a secret
 * file's name and contents. `value` is null while the editor does not hold
 * it (a saved value nobody revealed), and the row is then judged by its name
 * alone, as Render's is.
 */
export interface OidcRow {
  key: string | null;
  value: string | null;
  deleted?: boolean;
}

/**
 * The providers whose long-lived credentials the card's rows hold (`Sn`), in
 * the order they were found. A temporary AWS credential (an
 * `AWS_SESSION_TOKEN` key or an `ASIA…` value) anywhere in the card means the
 * card is already on short-lived credentials, so AWS is not recommended.
 */
export function detectOidcProviders(
  rows: readonly OidcRow[],
  { isFile }: { isFile: boolean },
): OidcProvider[] {
  const found = new Set<OidcProvider>();
  let temporaryAws = false;
  for (const { key, value, deleted } of rows) {
    if (deleted) continue;
    const provider = isFile
      ? secretFileProvider(key, value)
      : variableProvider(key, value);
    if (provider) found.add(provider);
    if (
      AWS_SESSION_KEY.test(key?.trim() ?? "") ||
      AWS_SESSION_VALUE.test(value?.trim() ?? "")
    ) {
      temporaryAws = true;
    }
  }
  if (temporaryAws) found.delete("aws");
  return [...found];
}

/** The enabled providers among those the card's rows hold. */
export function recommendedOidcProviders(
  rows: readonly OidcRow[],
  options: { isFile: boolean },
  enabled: readonly OidcProvider[],
): OidcProvider[] {
  if (enabled.length === 0) return [];
  return detectOidcProviders(rows, options).filter((provider) =>
    enabled.includes(provider),
  );
}

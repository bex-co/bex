/**
 * Render's New Traffic Rule (w6/m865, docs/render-artifacts/sandbox-groups.md
 * § Credentials): the provider presets, the injection types, the methods and
 * the client checks of each step, as Render's dashboard has them. The server
 * (`lego/backend/internal/sandbox/credentials_validate.go`) refuses the rest
 * and the dialog shows its reason, as Render's does.
 */

export const CREDENTIAL_TEMPLATE_PLACEHOLDER = "${SECRET}";

/** Render's per-group cap (ADR122 D1), which disables Add rule. */
export const MAX_GROUP_CREDENTIALS = 25;

export type CredentialPresetId = "openai" | "google" | "anthropic" | "custom";

export interface CredentialPreset {
  id: CredentialPresetId;
  /** A product name, the same in every language; Custom's is translated. */
  label: string;
  domain: string;
  header: string;
  template: string;
}

/** Render's four presets, in its order; choosing one fills these fields. */
export const CREDENTIAL_PRESETS: readonly CredentialPreset[] = [
  {
    id: "openai",
    label: "ChatGPT",
    domain: "api.openai.com",
    header: "Authorization",
    template: "Bearer ${SECRET}",
  },
  {
    id: "google",
    label: "Google",
    domain: "generativelanguage.googleapis.com",
    header: "x-goog-api-key",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
  },
  {
    id: "anthropic",
    label: "Anthropic",
    domain: "api.anthropic.com",
    header: "x-api-key",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
  },
  {
    id: "custom",
    label: "Custom",
    domain: "",
    header: "Authorization",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
  },
];

export const CUSTOM_PRESET = CREDENTIAL_PRESETS[3];

/** The preset a rule's tile shows: the one whose host it is, else Custom. */
export function presetForDomain(domain: string): CredentialPreset {
  return CREDENTIAL_PRESETS.find((p) => p.domain === domain) ?? CUSTOM_PRESET;
}

/** The credential id a preset proposes: its own id, or none for Custom. */
export function presetCredentialId(preset: CredentialPreset): string {
  return preset.id === "custom" ? "" : preset.id;
}

export const CREDENTIAL_INJECTION_TYPES = [
  "header",
  "basic",
  "cookie",
  "query",
] as const;

export type CredentialInjectionType =
  (typeof CREDENTIAL_INJECTION_TYPES)[number];

export function toInjectionType(raw: string): CredentialInjectionType {
  return (CREDENTIAL_INJECTION_TYPES as readonly string[]).includes(raw)
    ? (raw as CredentialInjectionType)
    : "header";
}

/** The name an injection type starts with when chosen. */
export function defaultInjectionName(type: CredentialInjectionType): string {
  return type === "header" ? "Authorization" : "";
}

/** Render's method checkboxes, in its order (and the order a rule keeps). */
export const CREDENTIAL_HTTP_METHODS = [
  "GET",
  "HEAD",
  "POST",
  "PUT",
  "PATCH",
  "DELETE",
  "OPTIONS",
] as const;

/** `methods` with `method` turned on or off, kept in Render's order. */
export function toggleMethod(
  methods: readonly string[],
  method: string,
  on: boolean,
): string[] {
  return on
    ? CREDENTIAL_HTTP_METHODS.filter((m) => m === method || methods.includes(m))
    : methods.filter((m) => m !== method);
}

const MAX_CREDENTIAL_VALUE_BYTES = 5120;

/** Render's Credential ID check. */
export function isValidCredentialId(id: string): boolean {
  return (
    /^[A-Za-z0-9._~-]+$/.test(id) &&
    id !== "." &&
    id !== ".." &&
    !id.startsWith("rnd-")
  );
}

/** Render's Secret value check: 5 KiB of UTF-8, no CR, LF or NUL. */
export function isValidCredentialValue(value: string): boolean {
  return (
    new TextEncoder().encode(value).length <= MAX_CREDENTIAL_VALUE_BYTES &&
    !/[\r\n\0]/.test(value)
  );
}

/** Render's Host Name check: a dotted hostname, no scheme, port or wildcard. */
export function isValidCredentialHost(host: string): boolean {
  return /^[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)+$/.test(host);
}

/** The Paths textarea's lines, trimmed, blank ones dropped. */
export function parsePathsText(pathsText: string): string[] {
  return pathsText
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);
}

/** Render's Paths check: each line an exact absolute path. */
export function isValidCredentialPaths(pathsText: string): boolean {
  return parsePathsText(pathsText).every((line) =>
    /^\/(?!\/)[^?*\\\r\n#%]*$/.test(line),
  );
}

/**
 * Render's Value template check: empty, or `${SECRET}` one to five times with
 * no other substitution.
 */
export function isValidCredentialTemplate(template: string): boolean {
  return (
    !template ||
    (template.includes(CREDENTIAL_TEMPLATE_PLACEHOLDER) &&
      !template
        .replaceAll(CREDENTIAL_TEMPLATE_PLACEHOLDER, "")
        .includes("${") &&
      template.split(CREDENTIAL_TEMPLATE_PLACEHOLDER).length <= 6)
  );
}

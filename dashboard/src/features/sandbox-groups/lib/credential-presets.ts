/**
 * Render's rule dialog (w6/m1161, docs/render-artifacts/sandbox-groups.md
 * § Credentials): the provider presets, the injection types, the methods and
 * the client checks of each step, as Render's dashboard has them since its
 * bundle of 2026-12-22. The server
 * (`lego/backend/internal/sandbox/credentials_validate.go`) refuses the rest
 * and the dialog shows its reason, as Render's does.
 */

import { ACCOUNT_API_KEYS_HASH } from "@/common/lib/account-settings-anchors";

export const CREDENTIAL_TEMPLATE_PLACEHOLDER = "${SECRET}";

/** Render's per-group cap (ADR122 D1), which disables Add rule. */
export const MAX_GROUP_CREDENTIALS = 25;

export type CredentialPresetId =
  "bex" | "openai" | "google" | "anthropic" | "github" | "custom";

export interface CredentialPreset {
  id: CredentialPresetId;
  /** A product name, the same in every language; Custom's is translated. */
  label: string;
  domain: string;
  header: string;
  template: string;
  /** Where the provider's keys are made, which Basics' sentence links. */
  keys?: {
    labelKey:
      | "sandboxGroups.credKeysBex"
      | "sandboxGroups.credKeysOpenAI"
      | "sandboxGroups.credKeysGoogle"
      | "sandboxGroups.credKeysAnthropic"
      | "sandboxGroups.credKeysGithub";
    url: string;
  };
}

/**
 * Render's six presets, in its order; choosing one fills these fields. Render
 * leads with its own API (`api.render.com`, a key from its account settings),
 * so bex leads with its own.
 */
export const CREDENTIAL_PRESETS: readonly CredentialPreset[] = [
  {
    id: "bex",
    label: "bex API",
    domain: "api.bex.co",
    header: "Authorization",
    template: "Bearer ${SECRET}",
    keys: {
      labelKey: "sandboxGroups.credKeysBex",
      url: `/settings#${ACCOUNT_API_KEYS_HASH}`,
    },
  },
  {
    id: "openai",
    label: "ChatGPT",
    domain: "api.openai.com",
    header: "Authorization",
    template: "Bearer ${SECRET}",
    keys: {
      labelKey: "sandboxGroups.credKeysOpenAI",
      url: "https://platform.openai.com/api-keys",
    },
  },
  {
    id: "google",
    label: "Google",
    domain: "generativelanguage.googleapis.com",
    header: "x-goog-api-key",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
    keys: {
      labelKey: "sandboxGroups.credKeysGoogle",
      url: "https://aistudio.google.com/app/apikey",
    },
  },
  {
    id: "anthropic",
    label: "Anthropic",
    domain: "api.anthropic.com",
    header: "x-api-key",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
    keys: {
      labelKey: "sandboxGroups.credKeysAnthropic",
      url: "https://platform.claude.com/settings/keys",
    },
  },
  {
    id: "github",
    label: "GitHub",
    domain: "api.github.com",
    header: "Authorization",
    template: "Bearer ${SECRET}",
    keys: {
      labelKey: "sandboxGroups.credKeysGithub",
      url: "https://github.com/settings/tokens",
    },
  },
  {
    id: "custom",
    label: "Custom",
    domain: "",
    header: "Authorization",
    template: CREDENTIAL_TEMPLATE_PLACEHOLDER,
  },
];

export const CUSTOM_PRESET = CREDENTIAL_PRESETS[CREDENTIAL_PRESETS.length - 1];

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

/** Each injection type's name, as the select, Summary and history show it. */
export const CREDENTIAL_INJECTION_LABEL = {
  header: "sandboxGroups.credInjectionHeader",
  basic: "sandboxGroups.credInjectionBasic",
  cookie: "sandboxGroups.credInjectionCookie",
  query: "sandboxGroups.credInjectionQuery",
} as const satisfies Record<CredentialInjectionType, string>;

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

/** Render's Host name check: a dotted hostname, no scheme, port or wildcard. */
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

/**
 * One path segment: a whole `*` or `**`, or nonempty text without
 * `/?*\#%` that is no dot segment (`.`/`..`, with a `;` suffix counting, as
 * the broker reads them). A single trailing slash is allowed; an empty
 * segment is not: bex-api refuses both, since the broker can never match a
 * credential onto a non-canonical path.
 */
const PATH_SEGMENT = String.raw`(?:\*\*?|(?!\.\.?(\/|;|$))[^/?*\\\r\n#%]+)`;
const PATH_PATTERN = new RegExp(
  String.raw`^\/(?:${PATH_SEGMENT}(?:\/${PATH_SEGMENT})*\/?)?$`,
);

/**
 * Render's Paths check since 2026-12-22: each line an absolute path whose
 * segments are text or a whole wildcard, `*` for one segment and `**` for one
 * or more (bex-api's `NormalizeCredentialPaths` takes the same segments).
 */
export function isValidCredentialPaths(pathsText: string): boolean {
  return parsePathsText(pathsText).every((line) => PATH_PATTERN.test(line));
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

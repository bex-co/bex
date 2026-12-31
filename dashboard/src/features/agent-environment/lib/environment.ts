// Pure draft/validation/error logic for the workspace agent environment
// (w10/m17/t005). The settings card owns only rendering and state; every
// decision about what is valid, what changed and which field a server refusal
// belongs to lives here so it is unit-testable without React.

import { CombinedGraphQLErrors } from "@apollo/client/errors";
import {
  graphQLErrorCode,
  graphQLErrorExtensions,
  hasGraphQLErrorCode,
  isForbiddenError,
  refusedEntry,
  failedWriteKey,
  WRITE_OUTCOME_UNKNOWN,
} from "@/common/lib/graphql-error";
import {
  AgentNetworkTier,
  type AgentEnvironmentFieldsFragment,
  type AgentEnvironmentInput,
} from "@/graphql/definitions";
import type { GithubCliChoice } from "@/features/agent-sessions/lib/github-cli";

/** The network-tier options, shared by the ready card and its skeleton. */
export const TIERS = [
  {
    tier: AgentNetworkTier.Registries,
    titleKey: "agentEnvironment.tierRegistriesTitle",
    descriptionKey: "agentEnvironment.tierRegistriesDescription",
  },
  {
    tier: AgentNetworkTier.Custom,
    titleKey: "agentEnvironment.tierCustomTitle",
    descriptionKey: "agentEnvironment.tierCustomDescription",
  },
  {
    tier: AgentNetworkTier.Full,
    titleKey: "agentEnvironment.tierFullTitle",
    descriptionKey: "agentEnvironment.tierFullDescription",
  },
] as const;

/**
 * The model list's choices, in the order the ready card and its skeleton draw
 * them: Devin's "Allow all models" (w10/m592), every workspace's default,
 * then its two filter types, one at a time (w10/m573). Each names the help
 * the section shows under the choice while it is in force.
 */
export const MODEL_FILTERS = [
  {
    mode: "all",
    labelKey: "agentEnvironment.modelsAll",
    helpKey: "agentEnvironment.modelsAllHelp",
  },
  {
    mode: "model",
    labelKey: "agentEnvironment.modelsByModel",
    helpKey: "agentEnvironment.modelsByModelHelp",
  },
  {
    mode: "provider",
    labelKey: "agentEnvironment.modelsByProvider",
    helpKey: "agentEnvironment.modelsByProviderHelp",
  },
] as const;

/**
 * How the model list is chosen: every catalog model, one added later
 * included ("all"), an allowlist ("model") or a filter by provider.
 */
export type ModelFilterMode = (typeof MODEL_FILTERS)[number]["mode"];

export type AgentEnvironmentView = AgentEnvironmentFieldsFragment;

/** The custom-host cap the backend enforces (sessionegress maxExtraDestinations). */
export const MAX_CUSTOM_HOSTS = 32;

/**
 * The model-id shape the backend accepts (agentsessions modelIDPattern):
 * provider ids and OpenRouter slugs, never whitespace or shell syntax.
 */
const MODEL_ID_PATTERN = /^[A-Za-z0-9][A-Za-z0-9._/:@~+[\]-]{0,254}$/;

// A DNS-1123 subdomain with at least two labels: what ExtraDestinations admits
// before its private/cluster-local and baseline checks (those stay server-side).
const DNS_LABEL = "[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?";
const HOSTNAME_PATTERN = new RegExp(`^${DNS_LABEL}(\\.${DNS_LABEL})+$`);

/**
 * Whether host is an IPv4 literal in a canonical or legacy inet_aton /
 * WHATWG spelling (127.1, 2130706433, 0x7f.0.0.1, a trailing dot): the
 * backend's ip_literal classification (sessionegress.IsIPLiteral, whose
 * legacy half is netutil.IsLegacyIPv4Literal), so the form refuses with the
 * server's reason instead of enabling a save the server refuses.
 */
function isIPLiteralHost(host: string): boolean {
  const parts = host.replace(/\.+$/, "").split(".");
  if (parts.length > 4) return false;
  return parts.every((part) =>
    /^0[xX][0-9a-fA-F]*$/.test(part) ? true : /^\d+$/.test(part),
  );
}

/** The editable fields, as the form holds them. */
export interface AgentEnvironmentDraft {
  networkTier: AgentNetworkTier;
  /** One hostname per line, as typed. */
  hostsText: string;
  defaultModel: string;
  /** The default sandbox template (w10/m519): always one the list names. */
  defaultTemplate: string;
}

export function draftFrom(env: AgentEnvironmentView): AgentEnvironmentDraft {
  return {
    networkTier: env.networkTier,
    hostsText: env.customHosts.join("\n"),
    defaultModel: env.defaultModel ?? "",
    defaultTemplate: env.defaultTemplate,
  };
}

/** The textarea's hostnames: trimmed, lowercased, blank lines dropped. */
export function parseHostLines(text: string): string[] {
  return text
    .split(/\r?\n/)
    .map((line) => line.trim().toLowerCase())
    .filter((line) => line !== "");
}

/**
 * A rejected host list, with the same `reason` vocabulary the backend's
 * AGENT_ENVIRONMENT_HOSTS_INVALID carries, so client and server errors share
 * one set of messages.
 */
export interface HostsProblem {
  reason: string;
  entry?: string;
}

/** The first problem with a custom host list, or null when it is acceptable. */
export function validateCustomHosts(hosts: string[]): HostsProblem | null {
  if (hosts.length > MAX_CUSTOM_HOSTS) return { reason: "too_many_entries" };
  const seen = new Set<string>();
  for (const host of hosts) {
    if (/[:/*?#@]/.test(host)) return { reason: "not_a_hostname", entry: host };
    if (isIPLiteralHost(host)) return { reason: "ip_literal", entry: host };
    if (host.length > 253 || !HOSTNAME_PATTERN.test(host)) {
      return { reason: "not_a_hostname", entry: host };
    }
    if (seen.has(host)) return { reason: "duplicate", entry: host };
    seen.add(host);
  }
  return null;
}

/** Whether a default-model value is acceptable ("" = provider default). */
export function validModel(model: string): boolean {
  return model === "" || MODEL_ID_PATTERN.test(model);
}

function sameHosts(a: string[], b: string[]): boolean {
  if (a.length !== b.length) return false;
  const left = [...a].sort();
  const right = [...b].sort();
  return left.every((host, i) => host === right[i]);
}

/**
 * The partial update the draft implies: only the fields that differ from the
 * saved environment. Custom hosts are sent only while the Custom tier is
 * selected (they are hidden and inert otherwise). On the platform route the
 * model is one of the catalog's (w10/m516) or "" for its default. The
 * default sandbox template is one of the environment's templates (w10/m519).
 * An empty object means nothing to save.
 */
export function buildPatch(
  saved: AgentEnvironmentView,
  draft: AgentEnvironmentDraft,
): AgentEnvironmentInput {
  const patch: AgentEnvironmentInput = {};
  if (draft.networkTier !== saved.networkTier) {
    patch.networkTier = draft.networkTier;
  }
  if (draft.networkTier === AgentNetworkTier.Custom) {
    const hosts = parseHostLines(draft.hostsText);
    if (!sameHosts(hosts, saved.customHosts)) patch.customHosts = hosts;
  }
  const model = draft.defaultModel.trim();
  if (model !== (saved.defaultModel ?? "")) patch.defaultModel = model;
  if (draft.defaultTemplate !== saved.defaultTemplate) {
    patch.defaultTemplate = draft.defaultTemplate;
  }
  return patch;
}

/** Client-side problems with a draft, keyed by field. */
export interface DraftProblems {
  hosts: HostsProblem | null;
  model: boolean;
}

export function draftProblems(draft: AgentEnvironmentDraft): DraftProblems {
  return {
    hosts:
      draft.networkTier === AgentNetworkTier.Custom
        ? validateCustomHosts(parseHostLines(draft.hostsText))
        : null,
    model: !validModel(draft.defaultModel.trim()),
  };
}

/** A save refusal, anchored to the field it belongs to when it has one. */
export type SaveError =
  | { field: "hosts"; problem: HostsProblem }
  | {
      field: "model" | "template" | "form";
      key: string;
      params?: Record<string, string>;
    };

/**
 * Maps a failed save onto a field by the server's stable code
 * (`graphQLErrorCode`), never its wording. Unknown failures become a
 * form-level error with the server's message as the fallback. A refusal
 * does not repeat the value it refused (ADR006, w22/m1214), so the model
 * and template it names are the ones this save sent, and a refused custom
 * host is the one this save sent at the refusal's `index` (w22/m1215).
 */
export function saveErrorFrom(
  err: unknown,
  sent: AgentEnvironmentInput = {},
): SaveError {
  if (CombinedGraphQLErrors.is(err)) {
    for (const item of err.errors) {
      const ext = (item.extensions ?? {}) as Record<string, unknown>;
      const str = (key: string) =>
        typeof ext[key] === "string" ? (ext[key] as string) : undefined;
      switch (graphQLErrorCode(item)) {
        case "AGENT_ENVIRONMENT_HOSTS_INVALID":
          return {
            field: "hosts",
            problem: {
              reason: str("reason") ?? "invalid",
              entry: refusedEntry(sent.customHosts, ext["index"]),
            },
          };
        case "AGENT_ENVIRONMENT_MODEL_INVALID":
          return { field: "model", key: "agentEnvironment.modelInvalid" };
        case "AGENT_ENVIRONMENT_MODEL_NOT_OFFERED":
          return {
            field: "model",
            key: "agentEnvironment.modelNotOfferedError",
            params: { model: str("model") ?? sent.defaultModel ?? "" },
          };
        case "AGENT_ENVIRONMENT_TEMPLATE_INVALID": {
          // The refusal lists the registered templates (w10/m519).
          const templates = Array.isArray(ext["templates"])
            ? (ext["templates"] as unknown[]).filter(
                (name): name is string => typeof name === "string",
              )
            : [];
          return {
            field: "template",
            key: "agentEnvironment.templateInvalidError",
            params: {
              template: str("template") ?? sent.defaultTemplate ?? "",
              templates: templates.join(", "),
            },
          };
        }
        case "AGENT_ENVIRONMENT_TIER_INVALID":
          return { field: "form", key: "agentEnvironment.tierInvalid" };
        case "FORBIDDEN":
          return { field: "form", key: "agentEnvironment.forbidden" };
        case WRITE_OUTCOME_UNKNOWN:
          return { field: "form", key: "common.outcomeUnknown" };
      }
    }
    const first = err.errors[0];
    if (first && graphQLErrorCode(first) !== "INTERNAL" && first.message) {
      return {
        field: "form",
        key: "agentEnvironment.saveFailedReason",
        params: { reason: first.message },
      };
    }
  }
  return { field: "form", key: "agentEnvironment.saveFailed" };
}

/** The reasons whose copy names no host. */
const LIST_REASONS = new Set(["too_many_entries", "empty"]);

/** The reasons whose copy names the refused host as `{entry}`. */
const ENTRY_REASONS = new Set([
  "whitespace",
  "not_a_hostname",
  "ip_literal",
  "private_name",
  "already_baseline",
  "duplicate",
]);

/**
 * The locale key + params that describe a host-list problem. A reason whose
 * copy names the host reads as the list's generic problem when the host is
 * unknown (a refusal of a list this save did not send).
 */
export function hostsProblemMessage(problem: HostsProblem): {
  key: string;
  params: Record<string, string | number>;
} {
  const reason =
    LIST_REASONS.has(problem.reason) ||
    (ENTRY_REASONS.has(problem.reason) && problem.entry !== undefined)
      ? problem.reason
      : "invalid";
  return {
    key: `agentEnvironment.hostsError.${reason}`,
    params: { entry: problem.entry ?? "", max: MAX_CUSTOM_HOSTS },
  };
}

/** The model-key bound the backend enforces (agentsessions maxModelKeyBytes). */
export const MAX_MODEL_KEY_LENGTH = 4096;

/**
 * The model provider key as it will be sent (ADR091 D7): surrounding
 * whitespace from a paste trimmed. Null when the server would refuse it with
 * AGENT_ENVIRONMENT_MODEL_KEY_INVALID — empty, too long, or containing
 * spaces or control characters.
 */
export function normalizeModelKey(text: string): string | null {
  const key = text.trim();
  if (
    key === "" ||
    new TextEncoder().encode(key).length > MAX_MODEL_KEY_LENGTH
  ) {
    return null;
  }
  // eslint-disable-next-line no-control-regex
  return /[\s\u0000-\u001f\u007f-\u009f]/.test(key) ? null : key;
}

/**
 * The locale key for a failed write a section saves on its own: the key a
 * server refusal's stable code names in `codes`, else the same refusal as
 * the card's other fields for a non-admin, else `retry`.
 */
function sectionErrorKey(
  err: unknown,
  retry: string,
  codes: Record<string, string> = {},
): string {
  for (const [code, key] of Object.entries(codes)) {
    if (hasGraphQLErrorCode(err, code)) return key;
  }
  return isForbiddenError(err)
    ? "agentEnvironment.forbidden"
    : failedWriteKey(err, retry);
}

/**
 * The locale key for a failed model-key write, by the server's stable code.
 * The key itself is never part of any message.
 */
export function modelKeyErrorKey(err: unknown): string {
  return sectionErrorKey(err, "agentEnvironment.modelKeySaveFailed", {
    AGENT_ENVIRONMENT_MODEL_KEY_INVALID: "agentEnvironment.modelKeyInvalid",
  });
}

/** The locale key for a failed GitHub CLI switch (w10/m524). */
export function githubCliErrorKey(err: unknown): string {
  return sectionErrorKey(err, "agentEnvironment.githubCliSaveFailed");
}

/** The locale key for a failed mandatory-off switch (w10/m561). */
export function githubCliMandatoryErrorKey(err: unknown): string {
  return sectionErrorKey(err, "agentEnvironment.githubCliMandatorySaveFailed");
}

/**
 * The locale key for a failed automations default (w10/m561): "on" is
 * refused while the workspace's gh off is mandatory.
 */
export function githubCliAutomationsErrorKey(err: unknown): string {
  return sectionErrorKey(
    err,
    "agentEnvironment.githubCliAutomationsSaveFailed",
    {
      AGENT_ENVIRONMENT_GITHUB_CLI_LOCKED:
        "agentEnvironment.githubCliAutomationsLocked",
    },
  );
}

/**
 * The update an automations-default choice sends (w10/m561): on or off binds
 * the sessions automations start, and inherit returns them to the workspace's
 * switch through resetAutomationsGithubCli, the explicit null the GraphQL
 * input cannot carry.
 */
export function automationsGithubCliInput(
  choice: GithubCliChoice,
): AgentEnvironmentInput {
  return choice === "inherit"
    ? { resetAutomationsGithubCli: true }
    : { automationsGithubCliEnabled: choice === "on" };
}

/**
 * The whole enabledModels list one switch implies (w10/m527): the catalog's
 * models in catalog order, `model` on or off and every other as saved. The
 * catalog's default (models[0]) always stays on, as the server requires.
 */
export function withModelToggled(
  env: AgentEnvironmentView,
  model: string,
  on: boolean,
): string[] {
  return env.models.filter(
    (m, i) => i === 0 || (m === model ? on : env.enabledModels.includes(m)),
  );
}

/**
 * Why a default model does not take effect on the platform catalog
 * (w10/m527): "off" when an admin turned it off, "retired" when the catalog
 * no longer has it. Sessions and automations that name no model then run the
 * catalog's default (models[0]). Null when it takes effect, when there is
 * none, and on the workspace's own key, where any model id stands.
 */
export function defaultModelUnoffered(
  env: AgentEnvironmentView,
  model: string,
): "off" | "retired" | null {
  if (model === "" || env.models.length === 0) return null;
  if (env.enabledModels.includes(model)) return null;
  return env.models.includes(model) ? "off" : "retired";
}

/**
 * A catalog model's provider (w10/m573), Devin's provider tag: its id's
 * prefix before the first "/", "" for an id with none.
 */
export function modelProvider(model: string): string {
  const slash = model.indexOf("/");
  return slash < 0 ? "" : model.slice(0, slash);
}

/** The catalog models of one provider, in catalog order (w10/m573). */
export function providerModels(
  env: AgentEnvironmentView,
  provider: string,
): string[] {
  return env.models.filter((m) => modelProvider(m) === provider);
}

/**
 * What the model list's controls show (w10/m573, w10/m592): its mode, Devin's
 * "Allow all models" or one of its two filter types, and the models or
 * providers on in each. Saved, it is the environment's; while a change saves,
 * it is that change.
 */
export interface ModelFilter {
  mode: ModelFilterMode;
  models: string[];
  providers: string[];
}

export function modelFilterOf(env: AgentEnvironmentView): ModelFilter {
  return {
    mode: env.allowAllModels
      ? "all"
      : env.enabledProviders != null
        ? "provider"
        : "model",
    models: env.enabledModels,
    providers: env.enabledProviders ?? [],
  };
}

/**
 * The whole enabledProviders list one provider switch implies (w10/m573):
 * the catalog's providers in catalog order, `provider` on or off and every
 * other as saved.
 */
export function withProviderToggled(
  env: AgentEnvironmentView,
  provider: string,
  on: boolean,
): string[] {
  const listed = env.enabledProviders ?? [];
  return env.providers.filter((p) =>
    p === provider ? on : listed.includes(p),
  );
}

/**
 * The providers switching the list to "By provider" allows (w10/m573): the
 * providers of the models on now, so the offer stays at least what it was
 * (from "All models", every provider); every provider when none of those
 * models has one.
 */
export function providersOfEnabledModels(env: AgentEnvironmentView): string[] {
  const on = env.providers.filter((p) =>
    env.enabledModels.some((m) => modelProvider(m) === p),
  );
  return on.length > 0 ? on : env.providers;
}

/**
 * The locale key for a failed model or provider switch or mode change
 * (w10/m527, m573, m592): a list or mode the server refuses means the
 * catalog or the model source changed since the card loaded.
 */
export function enabledModelsErrorKey(err: unknown): string {
  const refusal = graphQLErrorExtensions(
    err,
    "AGENT_ENVIRONMENT_MODELS_INVALID",
  );
  if (refusal?.["field"] === "enabledProviders") {
    return "agentEnvironment.modelsProvidersInvalid";
  }
  if (refusal?.["field"] === "allowAllModels") {
    return "agentEnvironment.modelsAllowAllInvalid";
  }
  return sectionErrorKey(err, "agentEnvironment.modelsSaveFailed", {
    AGENT_ENVIRONMENT_MODELS_INVALID: "agentEnvironment.modelsInvalid",
  });
}

/**
 * The bounds of a workspace's own idle timeout, in minutes (w6/m563, as
 * Devin's Enterprise customers can set 5 to 120): the lower one is also the
 * platform default every other plan keeps.
 */
export const IDLE_TIMEOUT_MIN = 5;
export const IDLE_TIMEOUT_MAX = 120;

/**
 * The idle timeout an admin typed, as whole minutes within the bounds, or
 * null for anything the server would refuse.
 */
export function parseIdleTimeout(text: string): number | null {
  const trimmed = text.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const minutes = Number(trimmed);
  return minutes >= IDLE_TIMEOUT_MIN && minutes <= IDLE_TIMEOUT_MAX
    ? minutes
    : null;
}

/**
 * The locale key for a failed idle timeout write (w6/m563): out of bounds,
 * or a workspace no longer on Enterprise.
 */
export function idleTimeoutErrorKey(err: unknown): string {
  return sectionErrorKey(err, "agentEnvironment.idleTimeoutSaveFailed", {
    AGENT_ENVIRONMENT_IDLE_TIMEOUT_INVALID:
      "agentEnvironment.idleTimeoutInvalid",
    PLAN_FEATURE_REQUIRED: "agentEnvironment.idleTimeoutEnterpriseOnly",
  });
}

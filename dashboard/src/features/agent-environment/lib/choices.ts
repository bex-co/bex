import { AgentNetworkTier } from "@/graphql/definitions";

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

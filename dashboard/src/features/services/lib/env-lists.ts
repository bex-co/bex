import { FilePlus2, Plus } from "lucide-react";
import type { EnvListKind } from "@/features/services/hooks/use-compact-env-lists";

/**
 * The rows an Environment card draws while its list is not known yet: two
 * variables and one secret file. A list already read, or one Apollo's cache
 * holds after an earlier visit, draws its own count (w1/211).
 */
export const REPRESENTATIVE_ENV_ROWS: Record<EnvListKind, number> = {
  env: 2,
  files: 1,
};

/**
 * Each empty list's way in, as its empty state draws it and its loading
 * frame reserves it: Add variable, filled (the card's only filled control),
 * and Add secret file.
 */
export const ENV_EMPTY_ACTIONS = {
  env: { Icon: Plus, label: "services.envAddVariable", variant: "default" },
  files: {
    Icon: FilePlus2,
    label: "services.secretFileAdd",
    variant: "outline",
  },
} as const satisfies Record<EnvListKind, unknown>;

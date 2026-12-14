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

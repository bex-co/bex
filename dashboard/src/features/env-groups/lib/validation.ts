import { isValidLabel } from "@/common/lib/utils/resource-label";
import {
  isValidEnvKey,
  isValidSecretFileName as isValidServiceSecretFileName,
} from "@/features/services/lib/environment-draft";

/**
 * A group name is a free-form label: bex-api holds it to core.CheckLabel (no
 * control characters, at most 100 code points) since w4/419, so the form checks
 * the same rule instead of "any non-empty" (w21/036).
 */
export function isValidEnvGroupName(name: string): boolean {
  return isValidLabel(name);
}

/** Render's key rule, within the platform's Secret-key bounds (w4/m739). */
export function isValidEnvVarKey(key: string): boolean {
  return isValidEnvKey(key.trim());
}

/** Render's file-name rule, within the platform's Secret-key bounds. */
export function isValidSecretFileName(name: string): boolean {
  return isValidServiceSecretFileName(name.trim());
}

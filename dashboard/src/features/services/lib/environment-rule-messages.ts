import type {
  EnvValueError,
  NameRuleError,
} from "@/features/services/lib/environment-draft";

/**
 * The message each refused name or value shows, shared by the Edit editors,
 * the create forms and the new-group page. Render's own rules read in its
 * words (w4/m739); the platform's bounds keep bex's sentence, which names
 * them.
 */
export const ENV_KEY_MESSAGES: Record<NameRuleError, string> = {
  invalid: "services.envKeyRule",
  single: "services.envKeySingle",
  platform: "services.envInvalidKey",
};

export const SECRET_FILE_NAME_MESSAGES: Record<
  Exclude<NameRuleError, "single">,
  string
> = {
  invalid: "services.secretFileNameRule",
  platform: "services.secretFileInvalidName",
};

export const ENV_VALUE_MESSAGES: Record<EnvValueError, string> = {
  whitespace: "services.environmentValueWhitespace",
  nul: "services.environmentValueNul",
  tooLarge: "services.environmentValueTooLarge",
  portInvalid: "services.environmentPortInvalid",
};

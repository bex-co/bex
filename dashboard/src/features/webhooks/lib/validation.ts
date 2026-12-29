import { isInvalidLabel } from "@/common/lib/utils/resource-label";
import type { WebhookFormField } from "@/features/webhooks/lib/errors";

export type WebhookFormErrors = Partial<Record<WebhookFormField, string>>;

export interface WebhookValidationInput {
  name: string;
  url: string;
  selectedEventCount: number;
  existingNames: string[];
  /** The endpoint's current name is allowed on Settings. */
  currentName?: string;
}

export function isValidWebhookHTTPSURL(value: string): boolean {
  try {
    const parsed = new URL(value.trim());
    return (
      parsed.protocol === "https:" &&
      parsed.host !== "" &&
      parsed.username === "" &&
      parsed.password === ""
    );
  } catch {
    return false;
  }
}

type WebhookValidationMessages = {
  nameRequired: string;
  /** The server's label rule: no control characters, at most 100 code points. */
  nameInvalid: string;
  nameDuplicate: string;
  urlRequired: string;
  urlHTTPS: string;
  eventsRequired: string;
};

/** Why a webhook name cannot be saved, or null. */
export function webhookNameError(
  input: Pick<WebhookValidationInput, "name" | "existingNames" | "currentName">,
  messages: WebhookValidationMessages,
): string | null {
  const name = input.name.trim();
  if (!name) return messages.nameRequired;
  if (isInvalidLabel(input.name)) return messages.nameInvalid;
  const normalized = name.toLocaleLowerCase();
  const current = input.currentName?.trim().toLocaleLowerCase();
  const taken =
    normalized !== current &&
    input.existingNames.some(
      (candidate) => candidate.trim().toLocaleLowerCase() === normalized,
    );
  return taken ? messages.nameDuplicate : null;
}

/** Why a webhook endpoint URL cannot be saved, or null. */
export function webhookUrlError(
  url: string,
  messages: WebhookValidationMessages,
): string | null {
  if (!url.trim()) return messages.urlRequired;
  return isValidWebhookHTTPSURL(url) ? null : messages.urlHTTPS;
}

/** Client-side preflight. The server remains authoritative under races. */
export function validateWebhookForm(
  input: WebhookValidationInput,
  messages: WebhookValidationMessages,
): WebhookFormErrors {
  const errors: WebhookFormErrors = {};
  const name = webhookNameError(input, messages);
  if (name) errors.name = name;
  const url = webhookUrlError(input.url, messages);
  if (url) errors.url = url;
  if (input.selectedEventCount === 0) {
    errors.events = messages.eventsRequired;
  }
  return errors;
}

export const webhookFieldOrder: WebhookFormField[] = [
  "name",
  "url",
  "events",
  "form",
];

export function clearWebhookFormError(
  errors: WebhookFormErrors,
  field: WebhookFormField,
): WebhookFormErrors {
  if (!errors[field]) return errors;
  const next = { ...errors };
  delete next[field];
  return next;
}

/**
 * Whether any field (name, URL, events) is invalid. A form-level refusal
 * (a plan or quota limit) highlights no field, so it must not trigger the
 * "Fix the highlighted fields" summary (w4/425).
 */
export function hasFieldErrors(errors: WebhookFormErrors): boolean {
  return Boolean(errors.name || errors.url || errors.events);
}

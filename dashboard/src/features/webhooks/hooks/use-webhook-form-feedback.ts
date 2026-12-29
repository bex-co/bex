import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { workspacePlanNameKey } from "@/features/workspaces/types";
import {
  WebhookMutationError,
  webhookErrorMessageKey,
  type WebhookFormField,
} from "@/features/webhooks/lib/errors";
import {
  clearWebhookFormError,
  validateWebhookForm,
  webhookFieldOrder,
  type WebhookFormErrors,
  type WebhookValidationInput,
} from "@/features/webhooks/lib/validation";

/** What a refused create or update says, and the field it belongs to. */
export function useWebhookMutationFeedback(
  mutationError: Error | null,
  fallbackMessage: string,
): { field: WebhookFormField; message: string } | null {
  const { t } = useTranslations();
  return useMemo(() => {
    if (!mutationError) return null;
    const field =
      mutationError instanceof WebhookMutationError
        ? mutationError.field
        : "form";
    if (
      mutationError instanceof WebhookMutationError &&
      mutationError.planLimit
    ) {
      const { plan, limit } = mutationError.planLimit;
      const planKey = workspacePlanNameKey(plan);
      return {
        field,
        message: t("webhooks.errors.planFull", {
          plan: planKey ? t(planKey) : plan,
          limit,
        }),
      };
    }
    const key = webhookErrorMessageKey(mutationError);
    return { field, message: key ? t(key) : fallbackMessage };
  }, [fallbackMessage, mutationError, t]);
}

/** The client-side refusals {@link validateWebhookForm} names. */
export function useWebhookValidationMessages() {
  const { t } = useTranslations();
  return useMemo(
    () => ({
      nameRequired: t("webhooks.validation.nameRequired"),
      nameInvalid: t("common.labelInvalid"),
      nameDuplicate: t("webhooks.validation.nameDuplicate"),
      urlRequired: t("webhooks.validation.urlRequired"),
      urlHTTPS: t("webhooks.validation.urlHTTPS"),
      eventsRequired: t("webhooks.validation.eventsRequired"),
    }),
    [t],
  );
}

export function useWebhookFormFeedback({
  mutationError,
  fallbackMessage,
  clearMutationError,
}: {
  mutationError: Error | null;
  fallbackMessage: string;
  clearMutationError: () => void;
}) {
  const [errors, setErrors] = useState<WebhookFormErrors>({});
  const nameRef = useRef<HTMLInputElement>(null);
  const urlRef = useRef<HTMLInputElement>(null);
  const eventsRef = useRef<HTMLDivElement>(null);
  // A form-level refusal (plan, quota, stale state) focuses its own alert,
  // never a field it says nothing about (w4/425).
  const formErrorRef = useRef<HTMLParagraphElement>(null);

  const focusField = useCallback((field: WebhookFormField) => {
    if (field === "name") nameRef.current?.focus();
    else if (field === "url") urlRef.current?.focus();
    else if (field === "events") eventsRef.current?.focus();
    else formErrorRef.current?.focus();
  }, []);

  const mutationFeedback = useWebhookMutationFeedback(
    mutationError,
    fallbackMessage,
  );

  useEffect(() => {
    if (mutationFeedback) focusField(mutationFeedback.field);
  }, [focusField, mutationFeedback]);

  const displayedErrors = useMemo(
    () =>
      mutationFeedback
        ? { ...errors, [mutationFeedback.field]: mutationFeedback.message }
        : errors,
    [errors, mutationFeedback],
  );

  const validationMessages = useWebhookValidationMessages();

  const validate = useCallback(
    (input: WebhookValidationInput) => {
      clearMutationError();
      const nextErrors = validateWebhookForm(input, validationMessages);
      setErrors(nextErrors);
      const first = webhookFieldOrder.find((field) => nextErrors[field]);
      if (first) focusField(first);
      return first == null;
    },
    [clearMutationError, focusField, validationMessages],
  );

  const clearField = useCallback(
    (field: WebhookFormField) => {
      setErrors((current) => clearWebhookFormError(current, field));
      clearMutationError();
    },
    [clearMutationError],
  );

  return {
    errors: displayedErrors,
    nameRef,
    urlRef,
    eventsRef,
    formErrorRef,
    validate,
    clearField,
  };
}

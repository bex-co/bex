import { useState } from "react";
import { useRouter } from "@tanstack/react-router";
import type { OryValidationErrorEvent } from "@ory/elements-react";
import { clearStoredOryFlow } from "@/common/hooks/use-ory-flow";
import { purposeOf } from "@/common/lib/ory/flow-submit";
import { SIGNED_IN_MEANWHILE_MESSAGE_ID } from "@/common/lib/ory/submit-unanswered";
import { invalidateSessionCache } from "@/common/server-fn/session";

/**
 * Whether another tab signed the browser in since the form was drawn, which
 * the form learns from its submit (submit-unanswered.ts): then what the form was
 * for. The root route's session names the account, if Kratos does.
 */
export function useSignedInMeanwhile(kind: "login" | "registration") {
  const router = useRouter();
  const [signedInMeanwhile, setSignedInMeanwhile] =
    useState<ReturnType<typeof purposeOf>>();

  const onValidationError = async ({ flow }: OryValidationErrorEvent) => {
    const { messages } = flow.ui;
    if (!messages?.some(({ id }) => id === SIGNED_IN_MEANWHILE_MESSAGE_ID))
      return;
    clearStoredOryFlow(kind);
    invalidateSessionCache();
    await router.invalidate();
    setSignedInMeanwhile(purposeOf(flow));
  };

  return { signedInMeanwhile, onValidationError };
}

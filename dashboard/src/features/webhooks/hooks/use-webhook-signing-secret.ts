import { useQuery } from "@apollo/client/react";
import { WebhookSigningSecretDocument } from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

export interface UseWebhookSigningSecretResult {
  /** "" while loading, after a failed read, and for anyone but an admin. */
  secret: string;
  error: Error | undefined;
  retry: () => void;
}

/**
 * An endpoint's signing secret for the Settings tab (w3/m282). `no-cache`
 * keeps it out of Apollo's cache, and Apollo runs no `no-cache` read during
 * the server render, so the page's HTML never carries it either. It is read on
 * mount rather than on Show or Copy: a browser may refuse a clipboard write
 * that waited on the network. Only a workspace admin is sent the value, so
 * nobody else asks, and losing the role drops it.
 */
export function useWebhookSigningSecret(
  id: string,
): UseWebhookSigningSecretResult {
  const { canManage } = useCapabilities();
  const { data, error, refetch } = useQuery(WebhookSigningSecretDocument, {
    variables: { id },
    fetchPolicy: "no-cache",
    errorPolicy: "none",
    skip: !canManage,
  });
  return {
    secret: data?.webhookEndpoint?.secret ?? "",
    error,
    // Another failure is already in `error`.
    retry: () => void refetch().catch(() => undefined),
  };
}

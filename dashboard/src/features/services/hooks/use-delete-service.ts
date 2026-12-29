import { shownName } from "@/common/lib/utils/shown-name";
import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { DeleteServiceDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import { useMarkServiceDeleting } from "@/features/services/lib/service-deleting";
import {
  protectedConfirmationFromError,
  type ProtectedActionResult,
} from "@/features/services/lib/protected-confirmation";

/**
 * A delete's outcome. A failure carries the sentence its dialog shows, as
 * Render's delete dialog shows "Unable to fully delete the service. Try
 * again?" in place of a toast (w1/m1200).
 */
export type DeleteServiceResult =
  | Exclude<ProtectedActionResult, { status: "error" }>
  | { status: "error"; message: string };

export interface UseDeleteServiceResult {
  /** Fires deleteService and surfaces an authoritative protected retry phrase. */
  remove: (
    id: string,
    name: string,
    confirmation?: string,
  ) => Promise<DeleteServiceResult>;
  /** True while the delete is in flight (disables the confirm control). */
  deleting: boolean;
}

/**
 * Wires Settings' Delete <Type> to bex-api's `deleteService`, which tears down
 * the App's Deployment/Service/Ingress (the delete half of Create/Suspend/Delete,
 * w2/m4). Destructive and irreversible, so callers gate it behind a typed-name
 * confirm. On success the deleted `Service` is evicted from the normalized cache
 * so the services list drops the row immediately — no stale row flashes before
 * the list's own refetch lands. It marks the delete on the surrounding detail
 * layout, clearing the mark on refusal (see service-deleting.ts, w4/340). A
 * refusal answers its sentence for the dialog to show: the admin-only reason,
 * the server's own words, or Render's "Unable to fully delete the service. Try
 * again?".
 */
export function useDeleteService(): UseDeleteServiceResult {
  const { t } = useTranslations();
  const [mutate] = useMutation(DeleteServiceDocument);
  const [deleting, setDeleting] = useState(false);
  const markServiceDeleting = useMarkServiceDeleting();

  const remove = useCallback(
    async (id: string, name: string, confirmation?: string) => {
      setDeleting(true);
      markServiceDeleting(true);
      try {
        await mutate({
          variables: { id, confirm: confirmation },
          update(cache) {
            cache.evict({ id: cache.identify({ __typename: "Service", id }) });
            cache.gc();
          },
        });
        toast.success(
          t("services.deleteSuccess", { name: shownName(name, id) }),
        );
        return { status: "success" } as const;
      } catch (err) {
        markServiceDeleting(false);
        const requiredConfirmation = protectedConfirmationFromError(err);
        if (requiredConfirmation) {
          return {
            status: "confirmation_required",
            confirmation: requiredConfirmation,
          } as const;
        }
        return {
          status: "error",
          message: adminOnlyErrorMessage(err, t("services.deleteFailed"), t),
        } as const;
      } finally {
        setDeleting(false);
      }
    },
    [mutate, t, markServiceDeleting],
  );

  return { remove, deleting };
}

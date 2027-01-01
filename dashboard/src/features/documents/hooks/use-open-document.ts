import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { DocumentDownloadUrlDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { relayableReason } from "@/common/lib/graphql-error";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Opens a document's file in a new tab, as Render does. The tab opens in the
 * click itself, before the address is known, or a popup blocker stops it; a
 * failure closes it again and says so here.
 */
export function useOpenDocument() {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [mutate] = useMutation(DocumentDownloadUrlDocument, {
    fetchPolicy: "no-cache",
  });
  const [opening, setOpening] = useState(false);

  const open = useCallback(
    async (documentId: string) => {
      if (currentWorkspaceId == null) return;
      const tab = window.open("", "_blank");
      // `noopener` would leave no tab to send to the file, so cut it by hand.
      if (tab) tab.opener = null;
      setOpening(true);
      try {
        const { data } = await mutate({
          variables: { ownerId: currentWorkspaceId, documentId },
        });
        const url = data?.documentDownloadURL;
        if (!url) throw new Error("documentDownloadURL returned no address");
        if (tab) tab.location.href = url;
        else window.open(url, "_blank", "noopener,noreferrer");
      } catch (err) {
        tab?.close();
        toast.error(t("documents.openError"), {
          description: relayableReason(err) || undefined,
        });
      } finally {
        setOpening(false);
      }
    },
    [mutate, t, currentWorkspaceId],
  );

  return { open, opening };
}

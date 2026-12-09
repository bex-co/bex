import { useCallback, useState } from "react";
import { useNavigate, useRouter } from "@tanstack/react-router";
import { useApolloClient, useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  BuildSourceBuildsDocument,
  TriggerBuildDocument,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";

export interface BuildLatestCommit {
  /** Builds the branch's latest commit; a failure is toasted. */
  build: () => Promise<void>;
  busy: boolean;
}

/**
 * Render's Manual Build → Build latest commit (w2/m862): one build of the
 * Build Source's branch head, with its cache, deployed to the linked services
 * whose Auto-Deploy is on (`deploy` omitted, autodeploy_only). Like Render's,
 * it then opens the new build, unless the user has moved to another page
 * meanwhile, and toasts only a failure.
 */
export function useBuildLatestCommit(buildSourceId: string): BuildLatestCommit {
  const { t } = useTranslations();
  const client = useApolloClient();
  const router = useRouter();
  const navigate = useNavigate();
  const [mutate] = useMutation(TriggerBuildDocument);
  const [busy, setBusy] = useState(false);

  const build = useCallback(async () => {
    const startPath = router.state.location.pathname;
    setBusy(true);
    try {
      const res = await mutate({
        variables: { buildSourceId, clearCache: "do_not_clear" },
      });
      const buildId = res.data?.triggerBuild?.id;
      if (!buildId) throw new Error("triggerBuild returned no build");
      await client
        .refetchQueries({ include: [BuildSourceBuildsDocument] })
        .catch(() => undefined);
      if (router.state.location.pathname === startPath) {
        await navigate({
          to: "/build-sources/$buildSourceId/builds/$buildId",
          params: { buildSourceId, buildId },
        });
      }
    } catch (err) {
      toast.error(
        mutationErrorMessage(err, t("buildSources.triggerBuildError")),
      );
    } finally {
      setBusy(false);
    }
  }, [buildSourceId, client, mutate, navigate, router, t]);

  return { build, busy };
}

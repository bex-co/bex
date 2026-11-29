import { useApolloClient } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useTranslations } from "@/common/hooks/use-translations";
import { EnvGroupsDocument, EnvironmentsDocument } from "@/graphql/definitions";
import { useEnvGroupMutations } from "@/features/env-groups/hooks/use-env-groups";
import {
  EnvGroupContentsFields,
  EnvGroupContentsInvalid,
} from "@/features/env-groups/components/env-group-contents-fields";
import { useEnvGroupContentsDraft } from "@/features/env-groups/hooks/use-env-group-contents-draft";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type { EnvironmentScope } from "@/features/environments/lib/environment-path";

/**
 * Render's New Environment Group page (w1/m684), at `/new/env-group` and,
 * inside an environment, `/project/<id>/environment/<envId>/new/env-group`:
 * the group's name, its Environment Variables (one empty row to start) and
 * Secret Files, and Create Environment Group. From an environment the group
 * is created in it and the page lands on the environment's section;
 * otherwise it is a workspace group and the page lands on Environment
 * Groups, as Render's does. Services are linked from the group's own page
 * afterwards, as on Render.
 */
export function NewEnvGroupPage({
  scope,
}: {
  /** The environment the group is created in; none is a workspace group. */
  scope?: EnvironmentScope;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const draft = useEnvGroupContentsDraft({ blankRow: true });
  // The page it lands on reads from a primed cache: re-read the lists the
  // new group joins first, so it is there on arrival.
  const { createGroup, busy } = useEnvGroupMutations(() =>
    Promise.all([
      currentWorkspaceId
        ? client.query({
            query: EnvGroupsDocument,
            variables: { ownerId: currentWorkspaceId },
            fetchPolicy: "network-only",
          })
        : null,
      scope
        ? client.query({
            query: EnvironmentsDocument,
            variables: { projectId: scope.projectId },
            fetchPolicy: "network-only",
          })
        : null,
    ]),
  );
  const canSubmit = draft.nameValid && draft.contentsDistinct && !busy;

  async function handleSubmit() {
    if (!canSubmit) return;
    if (!draft.contentsValid) {
      draft.setInvalid(true);
      return;
    }
    const id = await createGroup({
      ...draft.contents(),
      serviceIds: [],
      environmentId: scope?.environmentId ?? null,
    });
    if (!id) return;
    if (scope) {
      void navigate({
        to: "/project/$projectId/environment/$environmentId",
        params: scope,
      });
    } else {
      void navigate({ to: "/env-groups" });
    }
  }

  return (
    <PageFrame
      width="form"
      header={<PageHeader title={t("envGroups.newButton")} />}
    >
      <form
        noValidate
        className="space-y-6"
        onSubmit={(event) => {
          event.preventDefault();
          void handleSubmit();
        }}
      >
        <EnvGroupContentsFields draft={draft} />
        <EnvGroupContentsInvalid draft={draft} />
        <Button type="submit" disabled={!canSubmit}>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("envGroups.createSubmit")}
        </Button>
      </form>
    </PageFrame>
  );
}

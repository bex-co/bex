import { useApolloClient } from "@apollo/client/react";
import { useNavigate } from "@tanstack/react-router";
import {
  CreateForm,
  CreateSubmitButton,
} from "@/common/components/create-form";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { useCreatePress } from "@/common/hooks/use-create-press";
import { useTranslations } from "@/common/hooks/use-translations";
import { EnvGroupsDocument, EnvironmentsDocument } from "@/graphql/definitions";
import { useEnvGroupMutations } from "@/features/env-groups/hooks/use-env-group-mutations";
import { EnvGroupContentsFields } from "@/features/env-groups/components/env-group-contents-fields";
import { useEnvGroupContentsDraft } from "@/features/env-groups/hooks/use-env-group-contents-draft";
import {
  useHandedEnvGroupContents,
  type HandedEnvGroupContents,
} from "@/features/env-groups/hooks/use-handed-env-group-contents";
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
 * afterwards, as on Render. Opened from a service's Create environment
 * group, it starts with that service's variables (its Export menu, w4/m739)
 * or its variables and secret files (its Environment page, w6/211).
 */
export function NewEnvGroupPage({
  scope,
}: {
  /** The environment the group is created in; none is a workspace group. */
  scope?: EnvironmentScope;
}) {
  // The handed contents are known only once the page has hydrated, so the
  // form starts again with them if they arrive after a server render.
  const contents = useHandedEnvGroupContents();
  // Never those of the workspace page an environment's page was opened from,
  // which the router still names as the last one shown.
  const handed = scope ? null : contents;
  return (
    <NewEnvGroupForm
      key={handed ? "handed" : "blank"}
      scope={scope}
      handed={handed}
    />
  );
}

function NewEnvGroupForm({
  scope,
  handed,
}: {
  scope?: EnvironmentScope;
  handed?: HandedEnvGroupContents | null;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();
  const draft = useEnvGroupContentsDraft({
    blankRow: true,
    initialEnvVars: handed?.envVars,
    initialSecretFiles: handed?.secretFiles,
  });
  // The page it lands on reads from a primed cache: re-read the lists the
  // new group joins first, so it is there on arrival.
  const { createGroup, takenName } = useEnvGroupMutations(() =>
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
  const press = useCreatePress(draft.nameValid && draft.contentsValid);

  async function handleSubmit() {
    const id = await createGroup({
      ...draft.contents(),
      serviceIds: [],
      environmentId: scope?.environmentId ?? null,
    });
    if (!id) return;
    await (scope
      ? navigate({
          to: "/project/$projectId/environment/$environmentId",
          params: scope,
        })
      : navigate({ to: "/env-groups" }));
  }

  return (
    <PageFrame
      width="form"
      header={<PageHeader title={t("envGroups.newButton")} />}
    >
      <CreateForm admits={press.admits} onSubmit={handleSubmit}>
        <div className="space-y-6">
          <EnvGroupContentsFields
            draft={draft}
            pressed={press.pressed}
            takenName={takenName}
          />
          {press.pressed && !draft.contentsValid ? (
            <p className="text-destructive text-sm" role="alert">
              {t("envGroups.invalidInitialContents")}
            </p>
          ) : null}
          <CreateSubmitButton>{t("envGroups.createSubmit")}</CreateSubmitButton>
        </div>
      </CreateForm>
    </PageFrame>
  );
}

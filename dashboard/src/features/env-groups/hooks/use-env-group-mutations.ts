import { useCallback, useState } from "react";
import { useApolloClient, useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { trackOwnDelete } from "@/common/lib/own-delete";
import { placementErrorMessage } from "@/features/environments/lib/placement";
import { nonNull } from "@/common/lib/non-null";
import {
  CloneEnvGroupDocument,
  CreateEnvGroupDocument,
  DeleteEnvGroupDocument,
  DeleteEnvGroupVarDocument,
  EnvGroupSecretFileContentDocument,
  EnvGroupVarValueDocument,
  LinkEnvGroupDocument,
  MoveEnvGroupDocument,
  PatchEnvGroupEnvironmentDocument,
  RenameEnvGroupDocument,
  SetEnvGroupVarDocument,
  SetEnvGroupVarsDocument,
  UnlinkEnvGroupDocument,
  type PatchEnvGroupEnvironmentMutationVariables,
} from "@/graphql/definitions";
import type { TakenName } from "@/common/hooks/use-taken-name";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
  relayableReason,
  failureTitle,
} from "@/common/lib/graphql-error";
import { UNTIL_DISMISSED } from "@/common/lib/outcome-unknown-toast";
import { shownName } from "@/common/lib/utils/shown-name";
import { adminOnlyErrorMessage } from "@/features/capabilities/lib/admin-only";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type { CreateEnvGroupInput } from "@/features/env-groups/types";
import { DeployMode } from "@/graphql/schema-types";
import {
  startedLocation,
  targetKind,
  type DeployChoice,
  type DeployChoiceTarget,
  type TargetKind,
} from "@/features/services/lib/deploy-choices";
import { toastChange } from "@/features/services/lib/change-toast";
import type { EnvironmentPatchInput } from "@/features/services/lib/environment-draft";
import { revealedValue } from "@/features/services/lib/secret-store";
import type { OpenStarted } from "@/features/env-groups/hooks/use-open-started";
import type { en } from "@/i18n";

type Refetch = () => Promise<unknown>;

async function bestEffortRefetch(refetch: Refetch | undefined) {
  try {
    await refetch?.();
  } catch {
    // The write already succeeded. A cache refresh failure must not report the
    // mutation itself as failed; cache-and-network queries retry on next mount.
  }
}

/** A write that did not succeed: its title over bex-api's reason, if any. */
function toastFailure(title: string, reason: string) {
  toast.error(failureTitle(title, reason), {
    description: reason || undefined,
  });
}

/** Whether another group of the workspace has the name a create, rename or
 *  clone gave. */
function isNameTaken(error: unknown): boolean {
  return hasGraphQLErrorCode(error, "ENV_GROUP_NAME_EXISTS");
}

/**
 * The Link control's or Unlink dialog's choice (w4/m740): the DeployMode it
 * sends, and what Render's toast then says ("Linked shared to this web
 * service. Triggering a deploy."). The target names the kind of service the
 * toast says, and where what the choice started opens (w4/773).
 */
export interface LinkChoice {
  deployMode: DeployMode;
  groupName: string;
  target: DeployChoiceTarget;
  triggers: DeployChoice["triggers"];
}

type ChangedTitle = Record<TargetKind, keyof typeof en>;

/**
 * Render's toast names the kind of service it changed, lowercased (`j` in its
 * `evcommon` chunk): "web service", "cron job", "build source", and "service"
 * for a type it has no name for.
 */
const CHANGED_TITLE: Record<"true" | "false", ChangedTitle> = {
  true: {
    web: "envGroups.linkedToWebService",
    private: "envGroups.linkedToPrivateService",
    worker: "envGroups.linkedToBackgroundWorker",
    cron: "envGroups.linkedToCronJob",
    static: "envGroups.linkedToStaticSite",
    unknown: "envGroups.linkedToService",
    buildSource: "envGroups.linkedToBuildSource",
  },
  false: {
    web: "envGroups.unlinkedFromWebService",
    private: "envGroups.unlinkedFromPrivateService",
    worker: "envGroups.unlinkedFromBackgroundWorker",
    cron: "envGroups.unlinkedFromCronJob",
    static: "envGroups.unlinkedFromStaticSite",
    unknown: "envGroups.unlinkedFromService",
    buildSource: "envGroups.unlinkedFromBuildSource",
  },
};

function changedTitle(linked: boolean, target: DeployChoiceTarget) {
  return CHANGED_TITLE[`${linked}`][targetKind(target)];
}

/** Where a move or clone landed, so Render's success toast names it (w35/m1086). */
export type EnvGroupDestination =
  | { kind: "workspace"; workspaceName: string }
  | { kind: "environment"; environmentName: string; projectName: string };

export interface EnvGroupTransferContext {
  groupName: string;
  destination?: EnvGroupDestination;
}

export interface UseEnvGroupMutationsResult {
  createGroup: (input: CreateEnvGroupInput) => Promise<string | null>;
  renameGroup: (id: string, name: string) => Promise<boolean>;
  deleteGroup: (id: string, name?: string) => Promise<boolean>;
  /** With no choice, bex-api applies Render's default mode. */
  linkGroup: (
    id: string,
    serviceId: string,
    choice?: LinkChoice,
  ) => Promise<boolean>;
  unlinkGroup: (
    id: string,
    serviceId: string,
    choice?: LinkChoice,
  ) => Promise<boolean>;
  moveGroup: (
    id: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<boolean>;
  cloneGroup: (
    id: string,
    name: string,
    ownerId: string,
    environmentId: string | null,
    context?: EnvGroupTransferContext,
  ) => Promise<string | null>;
  busy: boolean;
  /** The name of the last create, rename or clone, when another group has it:
   *  its field says so (`useTakenName`), and no toast. */
  takenName: TakenName | null;
}

/**
 * Group lifecycle and service-link mutations shared by both dashboard
 * surfaces. With `openStarted`, a link or unlink made with a choice opens the
 * deploy or build it started, as Render's Environment page does (w4/773).
 */
export function useEnvGroupMutations(
  refetch?: Refetch,
  options: { skipRenameRefetch?: boolean; openStarted?: OpenStarted } = {},
): UseEnvGroupMutationsResult {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [createEnvGroup] = useMutation(CreateEnvGroupDocument);
  const [renameEnvGroup] = useMutation(RenameEnvGroupDocument);
  const [deleteEnvGroup] = useMutation(DeleteEnvGroupDocument);
  const [linkEnvGroup] = useMutation(LinkEnvGroupDocument);
  const [unlinkEnvGroup] = useMutation(UnlinkEnvGroupDocument);
  const [moveEnvGroup] = useMutation(MoveEnvGroupDocument);
  const [cloneEnvGroup] = useMutation(CloneEnvGroupDocument);
  const client = useApolloClient();
  const [busy, setBusy] = useState(false);
  const [takenName, setTakenName] = useState<TakenName | null>(null);

  const createGroup = useCallback(
    async (input: CreateEnvGroupInput) => {
      // Scoped to the switcher's selected workspace (w6/m24) — refused (never
      // sent with a null ownerId, which the backend would silently route to
      // the caller's default workspace) until the workspace list resolves,
      // mirroring useCreateApiKey.
      if (currentWorkspaceId == null) {
        toast.error(t("envGroups.createError", { name: input.name }));
        return null;
      }
      setBusy(true);
      setTakenName(null);
      try {
        const result = await createEnvGroup({
          variables: {
            name: input.name,
            ownerId: currentWorkspaceId,
            envVars: input.envVars,
            secretFiles: input.secretFiles,
            serviceIds: input.serviceIds,
            // Omitted/null is workspace scope — the wire shape the dialog sent
            // before w4/m111, preserved byte-for-byte for a Workspace create.
            environmentId: input.environmentId ?? null,
          },
        });
        const id = result.data?.createEnvGroup?.id ?? null;
        if (!id) throw new Error("createEnvGroup returned no id");
        await bestEffortRefetch(refetch);
        toast.success(t("envGroups.createSuccess", { name: input.name }));
        return id;
      } catch (error) {
        if (isNameTaken(error)) {
          setTakenName({ name: input.name });
        } else {
          toastFailure(
            t("envGroups.createError", { name: input.name }),
            placementErrorMessage(error, "", t),
          );
        }
        // A create that failed may still have been saved — its answer can be
        // lost after the write (w4/m206). Re-read the list before the user
        // retries, so a group that was created is there to be seen.
        await bestEffortRefetch(refetch);
        return null;
      } finally {
        setBusy(false);
      }
    },
    [createEnvGroup, currentWorkspaceId, refetch, t],
  );

  const renameGroup = useCallback(
    async (id: string, name: string) => {
      setBusy(true);
      setTakenName(null);
      try {
        await renameEnvGroup({ variables: { id, name } });
        if (!options.skipRenameRefetch) {
          await bestEffortRefetch(refetch);
        }
        toast.success(t("envGroups.renameSuccess", { name }));
        return true;
      } catch (error) {
        if (isNameTaken(error)) setTakenName({ name });
        else toastFailure(t("envGroups.renameError"), relayableReason(error));
        return false;
      } finally {
        setBusy(false);
      }
    },
    [options.skipRenameRefetch, refetch, renameEnvGroup, t],
  );

  const deleteGroup = useCallback(
    async (id: string, name?: string) => {
      setBusy(true);
      try {
        await trackOwnDelete(() => deleteEnvGroup({ variables: { id } }));
        client.cache.modify({
          fields: {
            envGroups(existing, { readField }) {
              if (!Array.isArray(existing)) return existing;
              return existing.filter(
                (reference) =>
                  readField("id", reference as { __ref: string }) !== id,
              );
            },
          },
        });
        const cacheID = client.cache.identify({ __typename: "EnvGroup", id });
        if (cacheID) client.cache.evict({ id: cacheID });
        // Deleting an environment-scoped group lands on its environment's
        // settings page (w35/m1086): evict cached environments so the
        // environment's envGroupIds list does not retain the deleted id.
        client.cache.evict({ id: "ROOT_QUERY", fieldName: "environments" });
        client.cache.gc();
        await bestEffortRefetch(refetch);
        toast.success(
          t("envGroups.deleteSuccess", { name: name?.trim() || id }),
        );
        return true;
      } catch (err) {
        toast.error(adminOnlyErrorMessage(err, t("envGroups.deleteError"), t));
        return false;
      } finally {
        setBusy(false);
      }
    },
    [client, deleteEnvGroup, refetch, t],
  );

  // One body for a link and an unlink. With a choice, Render's toast: what was
  // linked or unlinked, then what the choice starts, and then Render opens
  // what it started. With none, the group page's toast states bex-api's
  // default rule. A change whose rebuild was refused, or one refused itself,
  // reads as Render's warnings (w4/777).
  const { openStarted } = options;
  const changeLink = useCallback(
    async (
      linked: boolean,
      id: string,
      serviceId: string,
      choice?: LinkChoice,
    ) => {
      setBusy(true);
      try {
        const variables = { id, serviceId, deployMode: choice?.deployMode };
        const open = choice ? openStarted?.() : undefined;
        const started = linked
          ? (await linkEnvGroup({ variables })).data?.linkEnvGroup
          : (await unlinkEnvGroup({ variables })).data?.unlinkEnvGroup;
        await bestEffortRefetch(refetch);
        const title = choice
          ? t(changedTitle(linked, choice.target), { name: choice.groupName })
          : t(linked ? "envGroups.linkSuccess" : "envGroups.unlinkSuccess");
        // The change stood and its rebuild was refused: Render's "Linked …
        // We weren't able to trigger a deploy. <reason>", which opens
        // nothing. The list, read again above, shows the change.
        if (started?.rolloutError != null) {
          toastChange(t, title, choice?.triggers ?? null, started.rolloutError);
          return true;
        }
        if (!choice) {
          toast.success(title, {
            description: t(
              linked
                ? "envGroups.linkChangeNote"
                : "envGroups.unlinkChangeNote",
            ),
          });
        } else {
          toastChange(t, title, choice.triggers, null);
          const to = startedLocation(
            choice.target,
            serviceId,
            choice.deployMode,
            started,
          );
          if (to) open?.(to);
        }
        return true;
      } catch (err) {
        if (choice) {
          // Render's "We weren't able to link <group> to <service>. Refresh
          // and try again?", with bex-api's reason when it gave one.
          const reason = adminOnlyErrorMessage(err, "", t);
          toast.warning(
            failureTitle(
              t(linked ? "envGroups.linkRefused" : "envGroups.unlinkRefused", {
                name: choice.groupName,
                service: shownName(choice.target.name, serviceId),
              }),
              reason,
            ),
            {
              description: reason || undefined,
              ...UNTIL_DISMISSED,
            },
          );
        } else {
          toast.error(
            adminOnlyErrorMessage(
              err,
              t(linked ? "envGroups.linkError" : "envGroups.unlinkError"),
              t,
            ),
          );
        }
        // bex-api writes the link before it rebuilds, and a rebuild refused
        // for no reason it can name still answers as an error: read again.
        if (!choice || choice.deployMode === DeployMode.BuildAndDeploy) {
          await bestEffortRefetch(refetch);
        }
        return false;
      } finally {
        setBusy(false);
      }
    },
    [linkEnvGroup, openStarted, refetch, t, unlinkEnvGroup],
  );
  const linkGroup = useCallback(
    (id: string, serviceId: string, choice?: LinkChoice) =>
      changeLink(true, id, serviceId, choice),
    [changeLink],
  );
  const unlinkGroup = useCallback(
    (id: string, serviceId: string, choice?: LinkChoice) =>
      changeLink(false, id, serviceId, choice),
    [changeLink],
  );

  const moveGroup = useCallback(
    async (
      id: string,
      environmentId: string | null,
      context?: EnvGroupTransferContext,
    ) => {
      setBusy(true);
      try {
        await moveEnvGroup({
          variables: { id, environmentId: environmentId ?? "" },
        });
        // Environment reads also carry envGroupIds. Evict every argument-keyed
        // page so active watchers and the next Project visit cannot retain the
        // old source/target memberships after the normalized group updates.
        client.cache.evict({ id: "ROOT_QUERY", fieldName: "environments" });
        client.cache.gc();
        await bestEffortRefetch(refetch);
        const destination = context?.destination;
        if (context && destination?.kind === "environment") {
          toast.success(
            t("envGroups.moveSuccessEnvironment", {
              name: context.groupName,
              environment: destination.environmentName,
              project: destination.projectName,
            }),
          );
        } else if (context && destination?.kind === "workspace") {
          toast.success(
            t("envGroups.moveSuccessWorkspace", {
              name: context.groupName,
              workspace: destination.workspaceName,
            }),
          );
        } else {
          toast.success(t("envGroups.moveSuccess"));
        }
        return true;
      } catch (error) {
        toastFailure(
          t("envGroups.moveError"),
          placementErrorMessage(error, "", t),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [client, moveEnvGroup, refetch, t],
  );

  const cloneGroup = useCallback(
    async (
      id: string,
      name: string,
      ownerId: string,
      environmentId: string | null,
      context?: EnvGroupTransferContext,
    ) => {
      setBusy(true);
      setTakenName(null);
      try {
        const result = await cloneEnvGroup({
          variables: { id, name, ownerId, environmentId },
        });
        const cloneID = result.data?.cloneEnvGroup?.id ?? null;
        if (!cloneID) throw new Error("cloneEnvGroup returned no id");
        // The mutation returns the new object but does not append it to an
        // argument-keyed target list. Force that workspace's next list read to
        // the network before switching/navigating there, and evict cached
        // environments when cloning into an environment so landing on its
        // settings page immediately includes the new group (w35/007).
        client.cache.evict({
          id: "ROOT_QUERY",
          fieldName: "envGroups",
          args: { ownerId },
        });
        if (environmentId) {
          client.cache.evict({ id: "ROOT_QUERY", fieldName: "environments" });
        }
        client.cache.gc();
        if (ownerId === currentWorkspaceId) {
          await bestEffortRefetch(refetch);
        }
        const destination = context?.destination;
        if (context && destination?.kind === "environment") {
          toast.success(
            t("envGroups.cloneSuccessEnvironment", {
              name: context.groupName,
              environment: destination.environmentName,
              project: destination.projectName,
              cloneName: name,
            }),
          );
        } else if (context && destination?.kind === "workspace") {
          toast.success(
            t("envGroups.cloneSuccessWorkspace", {
              name: context.groupName,
              workspace: destination.workspaceName,
              cloneName: name,
            }),
          );
        } else {
          toast.success(t("envGroups.cloneSuccess", { name }));
        }
        return cloneID;
      } catch (error) {
        if (isNameTaken(error)) {
          setTakenName({ name, ownerId });
        } else {
          toastFailure(
            t("envGroups.cloneError"),
            placementErrorMessage(error, "", t),
          );
        }
        return null;
      } finally {
        setBusy(false);
      }
    },
    [client, cloneEnvGroup, currentWorkspaceId, refetch, t],
  );

  return {
    createGroup,
    renameGroup,
    deleteGroup,
    linkGroup,
    unlinkGroup,
    moveGroup,
    cloneGroup,
    busy,
    takenName,
  };
}

export type EnvGroupSaveMode = "save_only" | "deploy" | "rebuild";

/**
 * The group's staged-contents write. Two revisions stay distinct (w4/m161):
 * the latest *read* one lives on the polled EnvGroup and seeds future drafts;
 * the *base* one belongs to the open draft and is passed in here by the
 * editor. No poll or refetch ever substitutes for the base: that substitution
 * let an old draft overwrite another editor's newer save.
 */
export function useEnvGroupEnvironmentPatch(groupId: string, refetch: Refetch) {
  const [mutate, { loading }] = useMutation(PatchEnvGroupEnvironmentDocument);

  const save = useCallback(
    async (
      patch: EnvironmentPatchInput,
      saveMode: EnvGroupSaveMode,
      expectedRevision: string | undefined,
    ) => {
      // bex-api treats an omitted token as an unchecked write, so a missing
      // base fails closed here instead of being sent as null.
      if (!expectedRevision) {
        throw new Error("environment group draft has no base revision");
      }
      const variables: PatchEnvGroupEnvironmentMutationVariables = {
        id: groupId,
        ...patch,
        saveMode,
        expectedRevision,
      };
      const result = await mutate({ variables });
      const saved = result.data?.patchEnvGroupEnvironment;
      if (!saved?.revision) {
        throw new Error("environment group patch returned no revision");
      }
      await bestEffortRefetch(refetch);
      // Only a refused deploy changes the editor's toast, which names the
      // choice whatever each linked service did, as Render's does (w4/805).
      return {
        ...saved,
        failedServiceIds: (saved.failedServiceIds ?? []).filter(nonNull),
      };
    },
    [groupId, mutate, refetch],
  );

  return { save, saving: loading };
}

export function useRevealEnvGroupVar(groupId: string) {
  const client = useApolloClient();
  return useCallback(
    async (key: string): Promise<string> => {
      const result = await client.query({
        query: EnvGroupVarValueDocument,
        variables: { id: groupId, key },
        fetchPolicy: "no-cache",
        errorPolicy: "none",
      });
      return revealedValue(result.data?.envGroupVar?.value);
    },
    [client, groupId],
  );
}

export function useEnvGroupVarMutations(
  groupId: string,
  refetch: Refetch,
  hasLinkedServices = false,
) {
  const { t } = useTranslations();
  const [setEnvGroupVars] = useMutation(SetEnvGroupVarsDocument);
  const [setEnvGroupVar] = useMutation(SetEnvGroupVarDocument);
  const [deleteEnvGroupVar] = useMutation(DeleteEnvGroupVarDocument);
  const [busy, setBusy] = useState(false);

  const setVars = useCallback(
    async (envVars: Array<{ key: string; value: string }>) => {
      setBusy(true);
      try {
        await setEnvGroupVars({ variables: { id: groupId, envVars } });
        await bestEffortRefetch(refetch);
        if (hasLinkedServices) {
          toast.success(t("envGroups.varsSaveSuccess"), {
            description: t("envGroups.rolloutNote"),
          });
        } else toast.success(t("envGroups.varsSaveSuccess"));
        return true;
      } catch (err) {
        toast.error(mutationErrorMessage(err, t("envGroups.varsSaveError")));
        return false;
      } finally {
        setBusy(false);
      }
    },
    [groupId, hasLinkedServices, refetch, setEnvGroupVars, t],
  );

  const setVar = useCallback(
    async (key: string, value: string, generateValue?: boolean) => {
      setBusy(true);
      try {
        await setEnvGroupVar({
          variables: {
            id: groupId,
            key,
            value: generateValue ? undefined : value,
            generateValue: generateValue || undefined,
          },
        });
        await bestEffortRefetch(refetch);
        if (hasLinkedServices) {
          toast.success(t("envGroups.varSaveSuccess", { key }), {
            description: t("envGroups.rolloutNote"),
          });
        } else toast.success(t("envGroups.varSaveSuccess", { key }));
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("envGroups.varSaveError", { key })),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [groupId, hasLinkedServices, refetch, setEnvGroupVar, t],
  );

  const deleteVar = useCallback(
    async (key: string) => {
      setBusy(true);
      try {
        await deleteEnvGroupVar({ variables: { id: groupId, key } });
        await bestEffortRefetch(refetch);
        if (hasLinkedServices) {
          toast.success(t("envGroups.varDeleteSuccess", { key }), {
            description: t("envGroups.rolloutNote"),
          });
        } else toast.success(t("envGroups.varDeleteSuccess", { key }));
        return true;
      } catch (err) {
        toast.error(
          mutationErrorMessage(err, t("envGroups.varDeleteError", { key })),
        );
        return false;
      } finally {
        setBusy(false);
      }
    },
    [deleteEnvGroupVar, groupId, hasLinkedServices, refetch, t],
  );

  return { setVars, setVar, deleteVar, busy };
}

export function useRevealEnvGroupSecretFile(groupId: string) {
  const client = useApolloClient();
  return useCallback(
    async (name: string): Promise<string> => {
      const result = await client.query({
        query: EnvGroupSecretFileContentDocument,
        variables: { id: groupId, name },
        fetchPolicy: "no-cache",
        errorPolicy: "none",
      });
      return revealedValue(result.data?.envGroupSecretFile?.content);
    },
    [client, groupId],
  );
}

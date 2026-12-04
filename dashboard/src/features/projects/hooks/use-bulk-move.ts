import { useState } from "react";
import { toast } from "sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useSetEnvironmentServices } from "@/features/environments/hooks/use-set-environment-services";
import { useSetEnvironmentDatabases } from "@/features/environments/hooks/use-set-environment-databases";
import { useSetEnvironmentKeyValues } from "@/features/environments/hooks/use-set-environment-keyvalues";
import { useSetSandboxGroupEnvironment } from "@/features/sandbox-groups/hooks/use-set-sandbox-group-environment";
import { useStrandedLinkGuard } from "@/features/env-groups/hooks/use-stranded-link-guard";
import { WORKSPACE_SCOPE } from "@/features/env-groups/lib/scope";
import { strandedPromptItems } from "@/features/env-groups/lib/stranded";
import type { StrandedGroupPromptItem } from "@/features/environments/components/stranded-groups-confirm-dialog";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import type { ResourceSelection } from "@/features/projects/hooks/use-resource-selection";
import { useUngroupResources } from "@/features/projects/hooks/use-ungroup-resources";

export interface BulkMoveTarget {
  environment: EnvironmentView;
  /** What the picker shows: the name, or `project / name` across projects. */
  label: string;
}

export interface BulkMove {
  /** Move the selection into the environment with this id, or out of the
   *  project for `WORKSPACE_SCOPE`. */
  move: (targetId: string) => Promise<void>;
  /** True while a move to this target is in flight. */
  movingTo: (targetId: string) => boolean;
  /** The stranded-group confirmation a move is waiting on, or null. */
  strandedPrompt: { targetId: string; items: StrandedGroupPromptItem[] } | null;
  confirmStranded: () => void;
  dismissStranded: () => void;
}

/**
 * The selection toolbar's Move, shared by a project environment's card and the
 * Overview's ungrouped list (w4/m550). `targets` are the environments the
 * selection may move into, and `project` the one it may leave for the
 * workspace. Rows that moved leave the selection; rows whose write failed stay
 * selected, so a retry is one click.
 */
export function useBulkMove(
  selection: ResourceSelection,
  targets: EnvironmentView[],
  project?: Pick<ProjectView, "id" | "name">,
): BulkMove {
  const { t } = useTranslations();
  const { setServices, busyId: servicesBusyId } = useSetEnvironmentServices();
  const { setDatabases, busyId: databasesBusyId } =
    useSetEnvironmentDatabases();
  const { setKeyValues, busyId: keyValuesBusyId } =
    useSetEnvironmentKeyValues();
  const { setGroupsEnvironment, busyId: sandboxGroupsBusyId } =
    useSetSandboxGroupEnvironment();
  const { ungroup, ungrouping } = useUngroupResources();
  const guard = useStrandedLinkGuard();
  const [strandedPrompt, setStrandedPrompt] =
    useState<BulkMove["strandedPrompt"]>(null);
  const busyIds = [
    servicesBusyId,
    databasesBusyId,
    keyValuesBusyId,
    sandboxGroupsBusyId,
  ];

  async function move(targetId: string) {
    const target = targets.find((candidate) => candidate.id === targetId);
    const selectedRows = selection.selectedRows;
    if (!target && targetId !== WORKSPACE_SCOPE) return;
    if (selectedRows.length === 0) return;

    // w4/m238: a move that would leave a service linked to a group scoped
    // elsewhere asks first; with no stranded link the move is exactly the
    // single write it is today.
    const movingServiceIds = selectedRows
      .filter((row) => row.kind === "service")
      .map((row) => row.id);
    if (movingServiceIds.length > 0) {
      if (!guard.ready) {
        toast.error(t("environments.strandedScopeUnknown"));
        return;
      }
      const stranded = guard.strandedFor(movingServiceIds, target?.id ?? null);
      if (stranded.length > 0) {
        setStrandedPrompt({
          targetId,
          items: strandedPromptItems(stranded, guard.scopeNameFor),
        });
        return;
      }
    }
    await perform(targetId, selectedRows);
  }

  async function perform(targetId: string, selectedRows: ResourceRow[]) {
    if (targetId === WORKSPACE_SCOPE) {
      if (!project) return;
      const left = await ungroup(project, selectedRows);
      selection.deselect(new Set(left.map(resourceSelectionKey)));
      return;
    }
    const target = targets.find((candidate) => candidate.id === targetId);
    if (target) await performMove(target, selectedRows);
  }

  async function performMove(
    target: EnvironmentView,
    selectedRows: ResourceRow[],
  ) {
    // One entry per resource kind: which of the target's ids that kind already
    // holds, and the setter that replaces them. All three setters share the
    // same (id, name, ids) => Promise<boolean> shape, so the move is one loop.
    // An env group is never selected: it moves from its own page (w1/177).
    const kinds: Array<{
      kind: ResourceRow["kind"];
      current: string[];
      set: (id: string, name: string, ids: string[]) => Promise<boolean>;
    }> = [
      { kind: "service", current: target.serviceIds, set: setServices },
      { kind: "database", current: target.databaseIds, set: setDatabases },
      { kind: "keyvalue", current: target.keyValueIds, set: setKeyValues },
    ];
    const writes = kinds.map(async ({ kind, current, set }) => {
      const moving = selectedRows.filter((row) => row.kind === kind);
      if (moving.length === 0) return [];
      const succeeded = await set(target.id, target.name, [
        ...new Set([...current, ...moving.map((row) => row.id)]),
      ]);
      return succeeded ? moving.map(resourceSelectionKey) : [];
    });
    // A sandbox group is written on its own (Render's environment-resources
    // move, w22/m603), alongside the other kinds: each group that moved
    // leaves the selection, and each refused one stays for a retry.
    const sandboxGroups = selectedRows.filter(
      (row) => row.kind === "sandboxgroup",
    );
    const [moved, movedGroups] = await Promise.all([
      Promise.all(writes),
      setGroupsEnvironment(
        target,
        sandboxGroups.map(({ id, name }) => ({ id, name })),
      ),
    ]);
    selection.deselect(
      new Set([
        ...moved.flat(),
        ...sandboxGroups
          .filter((row) => movedGroups.has(row.id))
          .map(resourceSelectionKey),
      ]),
    );
  }

  return {
    move,
    movingTo: (targetId) =>
      targetId === WORKSPACE_SCOPE
        ? ungrouping
        : busyIds.some((id) => id === targetId),
    strandedPrompt,
    confirmStranded: () => {
      setStrandedPrompt(null);
      if (strandedPrompt) {
        void perform(strandedPrompt.targetId, selection.selectedRows);
      }
    },
    dismissStranded: () => setStrandedPrompt(null),
  };
}

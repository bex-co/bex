import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { placementIndex } from "@/features/environments/lib/placement";
import { inEnvironment } from "@/features/environments/lib/link-id";
import type { WorkspacePlacement } from "@/features/environments/lib/workspace-placement";
import { FILTER_KIND_BY_RESOURCE } from "@/features/projects/lib/resource-filter";
import {
  resourceSelectionKey,
  type ResourceRow,
} from "@/features/projects/types";

/** One resource Render's Move Services modal can move, and where it is now. */
export interface MoveCandidate {
  key: string;
  row: ResourceRow;
  environment?: EnvironmentView;
  /** Its environment's project, or the one a project-only resource is in. */
  project?: Pick<ProjectView, "id" | "name">;
}

/** A lookup of the environment each row is in. */
export function rowEnvironment(
  environments: EnvironmentView[],
): (row: ResourceRow) => EnvironmentView | undefined {
  const placed = placementIndex(environments);
  return (row) =>
    // A sandbox group names its environment instead of being listed by it.
    row.kind === "sandboxgroup"
      ? environments.find((environment) =>
          inEnvironment(row.sandboxGroup?.environmentId, environment.id),
        )
      : placed(FILTER_KIND_BY_RESOURCE[row.kind], row.id);
}

/** The rows outside environment `targetId`, each with where it is now. */
export function moveCandidates(
  targetId: string,
  rows: ResourceRow[],
  { projects, environments }: WorkspacePlacement,
): MoveCandidate[] {
  const environmentOf = rowEnvironment(environments);
  const projectById = new Map(projects.map((p) => [p.id, p]));
  const projectHolding = new Map(
    projects.flatMap((p) =>
      [...p.serviceIds, ...p.databaseIds, ...p.keyValueIds].map(
        (id) => [id, p] as const,
      ),
    ),
  );
  return rows.flatMap((row) => {
    const environment = environmentOf(row);
    if (environment && inEnvironment(targetId, environment.id)) return [];
    return [
      {
        key: resourceSelectionKey(row),
        row,
        environment,
        project: environment
          ? (projectById.get(environment.projectId) ?? {
              id: environment.projectId,
              name: environment.projectId,
            })
          : projectHolding.get(row.id),
      },
    ];
  });
}

/** One heading of the modal's list: a project, or none for the ungrouped. */
export interface MoveCandidateGroup {
  project: MoveCandidate["project"];
  candidates: MoveCandidate[];
}

/**
 * Render's list: the resources in no project first, by name, then each project
 * by name, its resources by environment and then by name. A project-only
 * resource (bex's, Render has none) comes before its project's environments.
 */
export function groupMoveCandidates(
  candidates: readonly MoveCandidate[],
  language: string,
): MoveCandidateGroup[] {
  const { compare } = new Intl.Collator([language], { numeric: true });
  const groups = new Map<string | undefined, MoveCandidateGroup>();
  for (const candidate of candidates) {
    const group = groups.get(candidate.project?.id);
    if (group) group.candidates.push(candidate);
    else {
      groups.set(candidate.project?.id, {
        project: candidate.project,
        candidates: [candidate],
      });
    }
  }
  for (const group of groups.values()) {
    group.candidates.sort(
      (a, b) =>
        compare(a.environment?.name ?? "", b.environment?.name ?? "") ||
        compare(a.row.name, b.row.name),
    );
  }
  return [...groups.values()].sort(
    (a, b) =>
      Number(a.project !== undefined) - Number(b.project !== undefined) ||
      compare(a.project?.name ?? "", b.project?.name ?? ""),
  );
}

/**
 * Render's search, which ignores the spaces and slashes typed: a name matches
 * when it holds the text, or the text's letters in order with each one next to
 * the last or at the start of a word ("web api" finds "web-public-api"). An id
 * matches only whole.
 */
export function matchesMoveSearch(
  { id, name }: Pick<ResourceRow, "id" | "name">,
  query: string,
): boolean {
  const text = query.replace(/[\s/]/g, "").toLowerCase();
  return (
    name.toLowerCase().includes(text) ||
    matchesWords(name, text) ||
    id.toLowerCase() === query.trim().toLowerCase()
  );
}

function matchesWords(name: string, text: string): boolean {
  // Every index the text so far can end at, from the first letter's on.
  let ends: number[] | null = null;
  for (const letter of text) {
    const next: number[] = [];
    for (let at = 0; at < name.length; at++) {
      if (name[at].toLowerCase() !== letter) continue;
      if (
        ends === null
          ? startsWord(name, at)
          : ends.some(
              (end) => at === end + 1 || (at > end && startsWord(name, at)),
            )
      ) {
        next.push(at);
      }
    }
    if (next.length === 0) return false;
    ends = next;
  }
  return true;
}

const isWordCharacter = (character: string) => /[\p{L}\p{N}]/u.test(character);
const isUpper = (character: string) => /\p{Lu}/u.test(character);

/** Where Render's search starts a word: after or at a separator, or at a
 *  capital that follows none. */
function startsWord(name: string, at: number): boolean {
  return (
    at === 0 ||
    !isWordCharacter(name[at - 1]) ||
    !isWordCharacter(name[at]) ||
    (isUpper(name[at]) && !isUpper(name[at - 1]))
  );
}

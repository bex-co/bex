import { useCallback } from "react";
import type { ApolloClient } from "@apollo/client";
import { useApolloClient } from "@apollo/client/react";
import {
  GitRepoBranchesNamedDocument,
  GitRepoRefBranchesDocument,
  RepoBranchesDocument,
} from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  branchSpellings,
  longestRefBranch,
  matchBranch,
  refBranchPrefixes,
  type BranchCheck,
} from "@/features/git/lib/branch-lookup";

/**
 * A connected repository's branches, none for any other (`repoBranches`); a
 * list that cannot be read is none, which leaves the spellings' answer.
 */
async function readBranchList(
  client: ApolloClient,
  repo: string,
  ownerId: string,
): Promise<string[]> {
  try {
    const { data } = await client.query({
      query: RepoBranchesDocument,
      variables: { repo, ownerId },
      fetchPolicy: "no-cache",
    });
    return (data?.repoBranches ?? []).filter((b): b is string => !!b);
  } catch {
    return [];
  }
}

/**
 * The repository reads behind Render's Branch fields (w2/m863), in the
 * selected workspace:
 *
 * - `checkBranch` looks a typed branch up before a form saves it, as Render's
 *   `gitRepoBranchesNamed` does: the name and its lower-case, upper-case and
 *   capitalized spellings, answered in the repository's own spelling. A branch
 *   list the form already holds answers first; when the spellings miss, the
 *   repository's branch list is read for the one branch that differs from the
 *   name only in case, as Render's search beside them does.
 * - `refBranch` reads a pasted `…/tree/<ref>` link as Render's
 *   `gitRepoRefBranches` does: the longest prefix of `ref` that is a branch,
 *   "" when none is, and null when the repository cannot be read or the
 *   read fails.
 */
export function useBranchLookup() {
  const client = useApolloClient();
  const { currentWorkspaceId } = useWorkspace();

  const checkBranch = useCallback(
    async (
      repo: string,
      typed: string,
      listed: readonly string[] = [],
    ): Promise<BranchCheck> => {
      const name = typed.trim();
      if (repo.trim() === "" || name === "") return { status: "unchecked" };
      // The selected workspace's connection reads the repository; until it
      // resolves there is none to ask through (ADR075 §6).
      if (currentWorkspaceId == null) return { status: "unchecked" };
      const known = matchBranch(listed, name);
      if (known !== undefined) return { status: "found", name: known };
      try {
        const { data } = await client.query({
          query: GitRepoBranchesNamedDocument,
          variables: {
            repo: repo.trim(),
            names: [name, ...branchSpellings(name)],
            ownerId: currentWorkspaceId,
          },
          fetchPolicy: "no-cache",
        });
        const found = data?.repoBranchesNamed;
        if (found == null) return { status: "unchecked" };
        const spelled = matchBranch(found, name);
        if (spelled !== undefined) return { status: "found", name: spelled };
        const branches = await readBranchList(
          client,
          repo.trim(),
          currentWorkspaceId,
        );
        const match = matchBranch(
          [...new Set([...found, ...listed, ...branches])],
          name,
        );
        return match === undefined
          ? { status: "missing" }
          : { status: "found", name: match };
      } catch {
        return { status: "failed" };
      }
    },
    [client, currentWorkspaceId],
  );

  const refBranch = useCallback(
    async (repo: string, ref: string): Promise<string | null> => {
      const prefixes = refBranchPrefixes(ref);
      if (repo.trim() === "" || prefixes.length === 0) return null;
      if (currentWorkspaceId == null) return null;
      try {
        const { data } = await client.query({
          query: GitRepoRefBranchesDocument,
          variables: {
            repo: repo.trim(),
            refBranchNames: prefixes,
            ownerId: currentWorkspaceId,
          },
          fetchPolicy: "no-cache",
        });
        const branches = data?.refBranches;
        return branches == null
          ? null
          : (longestRefBranch(ref, branches) ?? "");
      } catch {
        return null;
      }
    },
    [client, currentWorkspaceId],
  );

  return { checkBranch, refBranch };
}

import { useWorkspaceRoster } from "@/common/hooks/use-workspace-roster";

export interface PersonalWorkspace {
  /** True when the current workspace is the viewer's own personal one. */
  personal: boolean;
  /** True while the roster that tells is still loading. */
  loading: boolean;
}

/**
 * Whether the current workspace is the viewer's personal one (w4/857): the
 * workspace bex made at their first sign-in, while it stays bound to them,
 * which the roster marks `isOwner` on their own row (ADR024). It is how bex
 * reads Render's own test, the signed-in user's id equal to the owner's
 * (`user.id === owner.id`, its WorkspaceSettings chunk): Render's personal
 * owner is a user, and bex's is the workspace bound to that user. A member
 * who may not read the roster finds it empty, so nothing is personal to them.
 */
export function usePersonalWorkspace(): PersonalWorkspace {
  const { members, loading } = useWorkspaceRoster(false);
  return {
    personal: members.some((member) => member?.isSelf && member.isOwner),
    loading,
  };
}

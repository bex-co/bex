import { useEffect } from "react";
import { useLocation } from "@tanstack/react-router";
import { LoginRefusalDialog } from "@/features/workspaces/components/login-refusal-dialog";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useWorkspaceLoginBlock } from "@/features/workspaces/hooks/use-workspace-login-block";
import {
  clearLoginBlocks,
  isLoginRequirementExemptPath,
} from "@/features/workspaces/lib/workspace-login-block";

/**
 * Walls the selected workspace when bex-api has refused it for a login
 * requirement, instead of every query on the page failing on its own: Render's
 * dialog for that requirement over an empty page (`LoginRefusalDialog`). A
 * sign-in the requirement does not allow
 * (`WORKSPACE_GOOGLE_LOGIN_REQUIRED`, w7/m465, docs/ADR012-auth.md 9b; an
 * org's `WORKSPACE_LOGIN_METHOD_REQUIRED`, w1/m792, 9c) opens "Sign in with …
 * to access this team" (w1/219), and `WORKSPACE_2FA_REQUIRED` (w22/m402, 9a;
 * an org's, 9c) "Enable two-factor authentication to access this team"
 * (w1/259). The refusal is read in one place, the Apollo auth error link,
 * which records the workspace and the requirement in `workspace-login-block`;
 * this gate compares that record with the selection, so a refusal from
 * another workspace walls nothing until it is selected.
 *
 * Two exits keep it from becoming a trap. The account pages where a member
 * enrolls or connects Google (and the create-workspace page, and `/w/<id>`,
 * which the switcher opens) are never walled, and closing a dialog goes to
 * account security, as on Render, where the workspace switcher is usable again. And a recorded block is dropped on
 * leaving those pages, since the member may just have enrolled or connected
 * Google: the page's own queries then decide again, and the wall returns only
 * if the server still refuses.
 *
 * While the wall is up, the routed content is unmounted, so nothing under it
 * keeps querying a workspace that will only refuse.
 */
export function WorkspaceLoginGate({
  children,
}: {
  children: React.ReactNode;
}) {
  const { currentWorkspaceId, currentWorkspace } = useWorkspace();
  const block = useWorkspaceLoginBlock(currentWorkspaceId);
  const exempt = useLocation({
    select: (location) => isLoginRequirementExemptPath(location.pathname),
  });

  useEffect(() => {
    if (!exempt) return;
    return clearLoginBlocks;
  }, [exempt]);

  if (block === null || exempt || currentWorkspaceId === null) {
    return children;
  }
  // The name arrives with the workspace list; a block can be recorded first.
  return <LoginRefusalDialog block={block} owner={currentWorkspace} />;
}

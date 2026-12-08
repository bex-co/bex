import { LoginMethodRequiredDialog } from "@/features/workspaces/components/login-method-required-dialog";
import type { RequirementTeam } from "@/features/workspaces/components/requirement-dialog";
import { TwoFactorRequiredDialog } from "@/features/workspaces/components/two-factor-required-dialog";
import { requiredLoginMethods } from "@/features/workspaces/lib/required-login-methods";
import type { LoginBlock } from "@/features/workspaces/lib/workspace-login-block";

/**
 * Render's dialog for what bex-api refused: the sign-in one (w1/219) or the
 * 2FA one (w1/259). `owner` is who its row names: the workspace in use, or on
 * an org's own pages the org; null while the workspace list loads.
 */
export function LoginRefusalDialog({
  block,
  owner,
}: {
  block: LoginBlock;
  owner: RequirementTeam | null;
}) {
  return block.requirement === "googleLogin" ? (
    <LoginMethodRequiredDialog
      loginMethods={requiredLoginMethods(block.loginMethods)}
      owner={owner}
    />
  ) : (
    <TwoFactorRequiredDialog owner={owner} />
  );
}

import { Link } from "@tanstack/react-router";
import { LogOut } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import type { LoginRefusalOrganization } from "@/common/apollo/auth-error-link";
import { useTranslations } from "@/common/hooks/use-translations";
import { loginMethodBlockedCopy } from "@/features/organizations/lib/organization-login-methods";
import {
  WorkspaceBlockedExits,
  WorkspaceBlockedFrame,
} from "@/features/workspaces/components/workspace-blocked-frame";
import { GoogleSignInSection } from "@/features/workspaces/components/workspace-google-login-blocked-page";
import { WorkspaceGoogleLoginBlockedSkeleton } from "@/features/workspaces/components/workspace-google-login-blocked-skeleton";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * The ways back in under an org's allowed login methods: "Sign in with
 * Google" when Google is one of them (`GoogleSignInSection`), and signing out
 * to sign in with email and password when that is.
 */
export function LoginMethodSignInSection({
  loginMethods,
}: {
  loginMethods: readonly string[];
}) {
  const { t } = useTranslations();
  return (
    <>
      {loginMethods.includes("google") ? <GoogleSignInSection /> : null}
      {loginMethods.includes("pwd") ? (
        <section data-region="sign-in-password" className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <Button
              asChild
              variant={loginMethods.includes("google") ? "outline" : "default"}
            >
              <Link to="/auth/logout">
                <LogOut />
                {t("workspaces.loginMethodSignOut")}
              </Link>
            </Button>
          </div>
          <p className="text-xs text-muted-foreground">
            {t("workspaces.loginMethodSignOutHint")}
          </p>
        </section>
      ) : null}
    </>
  );
}

/**
 * The one page a member sees when bex-api refuses their workspace with
 * `WORKSPACE_LOGIN_METHOD_REQUIRED` (w1/m792, docs/ADR012-auth.md 9c): the
 * workspace's org allows email and password (alone or with Google), and this
 * sign-in is neither. It names the org and its methods, with the ways back
 * in and the shared exits (switch workspace, leave this one). Render's own
 * dialog for this ("Sign in with … to access this team") is w1/219's.
 */
export function WorkspaceLoginMethodBlockedPage({
  workspaceId,
  organization,
  loginMethods,
}: {
  workspaceId: string;
  organization: LoginRefusalOrganization | null;
  loginMethods: readonly string[];
}) {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  if (!currentWorkspace) {
    return <WorkspaceGoogleLoginBlockedSkeleton organization={organization} />;
  }
  return (
    <WorkspaceBlockedFrame
      testId="workspace-login-method-blocked"
      {...loginMethodBlockedCopy(t, organization, loginMethods)}
    >
      <LoginMethodSignInSection loginMethods={loginMethods} />
      <WorkspaceBlockedExits
        workspaceId={workspaceId}
        name={currentWorkspace.name}
      />
    </WorkspaceBlockedFrame>
  );
}

import { useTranslations } from "@/common/hooks/use-translations";
import { LoginBlockedCard } from "@/features/workspaces/components/workspace-blocked-frame";
import { LoginMethodRequiredDialog } from "@/features/workspaces/components/login-method-required-dialog";
import { requiredLoginMethods } from "@/features/workspaces/lib/required-login-methods";
import { TwoFactorEnrollSection } from "@/features/workspaces/components/workspace-two-factor-blocked-page";
import { twoFactorBlockedCopy } from "@/features/workspaces/lib/login-requirements";
import {
  clearLoginBlocks,
  type OrganizationLoginBlock,
} from "@/features/workspaces/lib/workspace-login-block";

/**
 * What an org page shows a person the org's own login setting refuses
 * (w7/m466, docs/ADR012-auth.md 9c), under the org page's header, so the org
 * navigation and the sidebar's workspace switcher stay usable; there is no
 * workspace here to leave. The org's name is the one the refusal carried.
 *
 * - A sign-in the org's login methods do not allow opens Render's "Sign in
 *   with … to access this team" dialog (w1/219), its row naming the org.
 *   `pending` (an org route's pending frame) leaves it out: the page that
 *   follows opens it once, rather than closing and opening it again.
 * - 2FA is the workspace blocked pages' card, naming the org, with "Check
 *   again" after enrolling: it drops the recorded block, the page's own check
 *   then asks the server again (`useOrganizationLoginCheck`), and the card
 *   comes straight back if it still refuses.
 */
export function OrganizationLoginBlocked({
  block,
  pending = false,
}: {
  block: OrganizationLoginBlock;
  pending?: boolean;
}) {
  const { t } = useTranslations();
  if (block.requirement === "googleLogin") {
    return pending ? null : (
      <LoginMethodRequiredDialog
        loginMethods={requiredLoginMethods(block.loginMethods)}
        owner={block.organization}
      />
    );
  }
  return (
    <div className="w-full max-w-xl" data-testid="organization-login-blocked">
      <LoginBlockedCard
        {...twoFactorBlockedCopy(t, block.organization)}
        heading="h2"
      >
        <TwoFactorEnrollSection onRecheck={clearLoginBlocks} />
      </LoginBlockedCard>
    </div>
  );
}

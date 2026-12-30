import {
  ACCOUNT_API_KEYS_HASH,
  ACCOUNT_SETTINGS_PATH,
} from "@/common/lib/account-settings-anchors";
import { useLayoutEffect } from "react";
import {
  getRouteApi,
  Link,
  useLocation,
  useNavigate,
} from "@tanstack/react-router";
import { useQuery } from "@apollo/client/react";
import { ShieldAlert } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { ACCOUNT_TWO_FACTOR_HASH } from "@/features/auth/lib/account-security";
import { AccountTwoFactorRequirementsDocument } from "@/graphql/definitions";
import { useOryFlow } from "@/common/hooks/use-ory-flow";
import { useScrollToHashedCard } from "@/common/hooks/use-scroll-to-hashed-card";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { useTranslations } from "@/common/hooks/use-translations";
import { ApiKeysPanel } from "@/features/api-keys/components/api-keys-panel";
import { SecurityComplianceSection } from "@/features/auth/pages/settings-page/security-compliance-section";
import { AccountDeletionCard } from "@/features/auth/pages/settings-page/account-deletion-card";
import { AccountSettingsFlow } from "@/features/auth/pages/settings-page/account-settings-flow";
import { AccountSettingsFlowSkeleton } from "@/features/auth/pages/settings-page/account-settings-flow-skeleton";
import { AppearanceCard } from "@/features/auth/pages/settings-page/appearance-card";
import { AccountAvatarCard } from "@/features/auth/pages/settings-page/account-avatar-card";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { SettingsNavigation } from "@/features/auth/pages/settings-page/settings-navigation";
import { SettingsSection } from "@/features/auth/pages/settings-page/settings-section";
import { ConnectGithubCard } from "@/features/git/components/connect-github-card";
import { SSHKeysPanel } from "@/features/ssh-keys/components/ssh-keys-panel";

const settingsRoute = getRouteApi("/settings");

/**
 * Render's account anchor for a section this page names otherwise (w3/m707):
 * its Account Security (password, sign-in methods, two-factor) is the Kratos
 * flow's cards under bex's Account section.
 */
const ACCOUNT_HASH_ALIASES: Readonly<Record<string, string>> = {
  "account-security": "account",
};

/**
 * Account settings — Kratos's settings flow (profile + password). This is
 * also where the recovery flow (forgot-password) lands once its code is
 * verified, since Kratos redirects a completed recovery straight to
 * `settings_ui_url` to let the user set a new password.
 */
export default function SettingsPage() {
  const search = settingsRoute.useSearch();
  // Kratos sends the browser there after each Save, and the flow, read again,
  // then says "Your changes have been saved!".
  const flow = useOryFlow("settings", search.flow, {
    returnTo: ACCOUNT_SETTINGS_PATH,
  });
  const { t } = useTranslations();
  const navigate = useNavigate();
  const hash = useLocation({ select: (location) => location.hash });
  // Render links `/u/settings#build-pipeline` and `/u/<id>/settings#build-pipeline`;
  // on a full load the fragment never reaches SSR, so `u.$` redirects to
  // `/settings` and the browser re-attaches `#build-pipeline` here (w3/147).
  const movedToBuildPipeline = hash === "build-pipeline";
  const { data, refetch } = useQuery(AccountTwoFactorRequirementsDocument, {
    fetchPolicy: "cache-and-network",
    skip: movedToBuildPipeline,
  });
  const twoFactor = data?.accountTwoFactorRequirements;
  // Render names three teams, then counts the rest.
  const teamNames = twoFactor?.requiredBy.slice(0, 3).join(", ") ?? "";
  const moreTeams = (twoFactor?.requiredBy.length ?? 0) - 3;
  useLayoutEffect(() => {
    if (!movedToBuildPipeline) return;
    void navigate({
      to: "/workspace/settings",
      hash: "build-pipeline",
      replace: true,
    });
  }, [movedToBuildPipeline, navigate]);
  useScrollToHashedCard(
    "/settings",
    !movedToBuildPipeline,
    ACCOUNT_HASH_ALIASES,
    search["add-api-key"] ? ACCOUNT_API_KEYS_HASH : undefined,
  );

  return (
    <DashboardLayout>
      <PageFrame
        header={
          <PageHeader
            title={t("auth.settingsTitle")}
            description={t("auth.settingsSubtitle")}
          />
        }
        navigation={<SettingsNavigation />}
      >
        <div className="space-y-10">
          <SettingsSection
            id="account"
            title={t("auth.accountSection")}
            description={t("auth.accountSectionSubtitle")}
          >
            {twoFactor &&
            !twoFactor.enrolled &&
            twoFactor.requiredBy.length > 0 ? (
              <Alert className="border-amber-500/40 bg-amber-500/10">
                <ShieldAlert />
                <AlertTitle>
                  {t("auth.accountTwoFactorRequiredTitle")}
                </AlertTitle>
                <AlertDescription>
                  <p>
                    {t("auth.accountTwoFactorRequiredBody", {
                      teams:
                        moreTeams > 0
                          ? t("auth.accountTwoFactorMoreTeams", {
                              teams: teamNames,
                              count: moreTeams,
                            })
                          : teamNames,
                    })}
                  </p>
                  <Link
                    to="/settings"
                    search={search}
                    hash={ACCOUNT_TWO_FACTOR_HASH}
                    className="font-medium text-foreground underline underline-offset-4"
                  >
                    {t("auth.accountTwoFactorSetup")}
                  </Link>
                </AlertDescription>
              </Alert>
            ) : null}
            {flow ? (
              <AccountSettingsFlow
                flow={flow}
                onSuccess={(event) => {
                  if (
                    "method" in event &&
                    (event.method === "totp" || event.method === "webauthn")
                  ) {
                    void refetch().catch(() => undefined);
                  }
                }}
              />
            ) : (
              <AccountSettingsFlowSkeleton />
            )}
            {/* Render's Avatar row follows the profile (w1/m648). */}
            <AccountAvatarCard />
          </SettingsSection>

          {/* Render's Appearance, after the profile as Render orders it
              (w3/m528); a log explorer's Options ▸ Theme Settings opens it. */}
          <SettingsSection
            id="appearance"
            title={t("auth.appearanceSection")}
            description={t("auth.appearanceSectionSubtitle")}
          >
            <AppearanceCard />
          </SettingsSection>

          <SettingsSection
            id="integrations"
            title={t("auth.integrationsSection")}
            description={t("auth.integrationsSectionSubtitle")}
          >
            <ConnectGithubCard
              callbackError={search.git_error}
              claimSelectionId={search.git_claim_selection}
            />
          </SettingsSection>

          <SettingsSection
            id="access"
            title={t("auth.accessSection")}
            description={t("auth.accessSectionSubtitle")}
          >
            <ApiKeysPanel
              openCreateFromLink={search["add-api-key"]}
              onDismissCreateLink={() => {
                void navigate({
                  to: "/settings",
                  search: (previous) => ({
                    ...previous,
                    "add-api-key": undefined,
                  }),
                  hash: true,
                  replace: true,
                  resetScroll: false,
                });
              }}
            />
            <SSHKeysPanel />
          </SettingsSection>

          <SecurityComplianceSection />

          <SettingsSection
            id="danger-zone"
            title={t("auth.dangerZoneSection")}
            description={t("auth.dangerZoneSectionSubtitle")}
          >
            <AccountDeletionCard />
          </SettingsSection>
        </div>
      </PageFrame>
    </DashboardLayout>
  );
}

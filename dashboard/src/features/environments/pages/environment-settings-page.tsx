import type { ReactNode } from "react";
import { getRouteApi, useRouterState } from "@tanstack/react-router";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { useScrollToHashedCard } from "@/common/hooks/use-scroll-to-hashed-card";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useEnvironments,
  type EnvironmentView,
} from "@/features/environments/hooks/use-environments";
import { useEnvironmentSettingsAccess } from "@/features/environments/hooks/use-environment-settings-access";
import { useProtectedPlacement } from "@/features/environments/hooks/use-protected-placement";
import { inEnvironment } from "@/features/environments/lib/link-id";
import {
  EnvironmentConnectionsCard,
  EnvironmentDeleteCard,
  EnvironmentNameCard,
  EnvironmentPermissionsCard,
} from "@/features/environments/components/environment-settings-cards";
import { EnvironmentEnvGroupsCard } from "@/features/environments/components/environment-env-groups-card";
import { EnvironmentNetworkingCard } from "@/features/environments/components/environment-networking-card";
import { EnvironmentSettingsNavigation } from "@/features/environments/components/environment-settings-navigation";
import type { EnvironmentSettingsSection } from "@/features/environments/lib/settings";

const settingsRoute = getRouteApi(
  "/project/$projectId/environment/$environmentId/settings",
);

/**
 * Render's environment settings page: Name, Permissions,
 * Cross-Environment Connections, Environment Groups, Networking and Delete
 * Environment, under "Environment settings". bex has no dedicated static IPs,
 * so Render's Dedicated IPs card has no counterpart (ADR018).
 */
export function EnvironmentSettingsPage() {
  const { t } = useTranslations();
  const { projectId, environmentId } = settingsRoute.useParams();
  const loaded = settingsRoute.useLoaderData();
  // The loader primed the list, and every save writes the environment it
  // answers into it, so the page reads it once rather than polling.
  const { environments } = useEnvironments(projectId, { poll: false });
  const placement = useProtectedPlacement();
  // The live list keeps the cards current after a save; the loader's copy
  // covers its first paint and a moment the list does not have it.
  const environment: EnvironmentView | undefined =
    environments.find((candidate) =>
      inEnvironment(environmentId, candidate.id),
    ) ??
    (loaded.environment.state === "ready"
      ? loaded.environment.resource
      : undefined);
  const {
    sections,
    createReason,
    renameReason,
    deleteReason,
    permissionsGated,
    connectionsGated,
    belowScale,
  } = useEnvironmentSettingsAccess(environment);
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  useScrollToHashedCard(pathname, environment !== undefined);

  if (!environment) {
    return (
      <PageFrame
        header={<PageHeader title={t("environments.settingsPageTitle")} />}
      >
        <p className="text-sm text-destructive">
          {t("environments.errorBody")}
        </p>
      </PageFrame>
    );
  }

  const groupReason =
    createReason ??
    (placement.restricts(environment) ? placement.reason : undefined);
  const cards: Record<EnvironmentSettingsSection, ReactNode> = {
    name: (
      <EnvironmentNameCard environment={environment} reason={renameReason} />
    ),
    permissions: (
      <EnvironmentPermissionsCard
        key={environment.protectedStatus}
        environment={environment}
        gated={permissionsGated}
      />
    ),
    "cross-environment-connections": (
      <EnvironmentConnectionsCard
        key={String(environment.networkIsolationEnabled)}
        environment={environment}
        projectName={loaded.projectName}
        gated={connectionsGated}
      />
    ),
    "environment-groups": (
      <EnvironmentEnvGroupsCard
        environment={environment}
        createReason={groupReason}
      />
    ),
    networking: (
      <EnvironmentNetworkingCard
        environment={environment}
        belowScale={belowScale}
      />
    ),
    "delete-environment": (
      <EnvironmentDeleteCard
        environment={environment}
        // A project's only environment is the one Render will not delete
        // (the loader primed the list this reads).
        onlyEnvironment={environments.length === 1}
        deniedReason={deleteReason}
      />
    ),
  };

  return (
    <PageFrame
      header={<PageHeader title={t("environments.settingsPageTitle")} />}
      navigation={<EnvironmentSettingsNavigation sections={sections} />}
    >
      {sections.map((section) => (
        <section
          key={section}
          id={section}
          className={SECTION_NAVIGATION_TARGET_CLASS}
        >
          {cards[section]}
        </section>
      ))}
    </PageFrame>
  );
}

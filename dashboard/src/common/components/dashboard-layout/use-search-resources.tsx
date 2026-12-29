import { useMemo } from "react";
import {
  Box,
  Boxes,
  Database,
  FolderKanban,
  KeyRound,
  Layers,
  Package,
  SquareStack,
  Webhook,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { Badge } from "@/common/components/ui/badge";
import { useTranslations } from "@/common/hooks/use-translations";
import { isTransientReadError } from "@/common/lib/resource-read-state";
import {
  newestDate,
  type SearchGroup,
  type SearchResource,
} from "./search-matching";
import type { ResultRow, ResultTarget } from "./search-result-item";
import { BlueprintStatusBadge } from "@/features/blueprints/components/blueprint-status-badge";
import { useBlueprints } from "@/features/blueprints/hooks/use-blueprints";
import { useBuildSourcesList } from "@/features/build-sources/hooks/use-build-sources-list";
import { DatabaseStatusBadge } from "@/features/databases/components/database-status-badge";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import { useWorkspacePlacement } from "@/features/environments/hooks/use-workspace-placement";
import { placementIndex } from "@/features/environments/lib/placement";
import { KeyValueStatusBadge } from "@/features/keyvalue/components/key-value-status-badge";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { ProjectHealth } from "@/features/projects/components/project-health";
import {
  toDatabaseRow,
  toKeyValueRow,
  toServiceRow,
} from "@/features/projects/hooks/use-grouped-resources";
import { useProjects } from "@/features/projects/hooks/use-projects";
import type { ProjectResourceFamily } from "@/features/projects/lib/resource-filter";
import { SandboxGroupStatusBadge } from "@/features/sandbox-groups/components/sandbox-group-status-badge";
import { useSandboxGroups } from "@/features/sandbox-groups/hooks/use-sandbox-groups";
import { ServiceStatusBadge } from "@/features/services/components/service-status-badge";
import { useServices } from "@/features/services/hooks/use-services";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  deriveServiceType,
  SERVICE_TYPE_ICON,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import type { ServiceTypeKey } from "@/features/services/types";
import { WebhookLatestBadge } from "@/features/webhooks/components/webhook-latest-badge";
import { useWebhooks } from "@/features/webhooks/hooks/use-webhooks";

/** Render's words that find a service of each kind. */
const SERVICE_KEYWORDS: Record<ServiceTypeKey, readonly string[]> = {
  static: ["static", "static site", "static sites"],
  web: ["web", "web service", "web services"],
  cron: ["cron", "cron job", "cron jobs"],
  worker: ["worker", "background worker", "background workers"],
  private: ["pserv", "private", "private service", "private services"],
  unknown: [],
};

/** Render's words that find everything under Services. */
const ANY_SERVICE_KEYWORDS = ["service", "services"];

/** Render's words that find a sandbox group. */
const SANDBOX_GROUP_KEYWORDS = [
  "sandbox",
  "sandboxes",
  "pool",
  "pools",
  "sandbox group",
  "sandbox groups",
  "snapshot",
  "snapshots",
  "sandbox snapshot",
  "sandbox snapshots",
  "sandbox image",
  "sandbox images",
  "sandbox build",
  "sandbox builds",
];

/** A resource the palette can list: what finds it, and its row. */
export interface PaletteResource extends SearchResource, ResultRow {
  target: ResultTarget;
}

/** Each list is read once as the search opens, over the cached rows. */
const ONCE = { poll: false, refresh: true };

/**
 * Everything the search lists, from the workspace's own lists.
 *
 * It reads each list once as it opens and never polls: it is open for seconds,
 * and a timer per list would drift into its own round trips beside the page's
 * own polling readers (w36/m1148).
 */
export function useSearchResources() {
  const { t } = useTranslations();
  const services = useServices(ONCE);
  const databases = useDatabases(ONCE);
  const keyValues = useKeyValues(ONCE);
  const projects = useProjects({ poll: false });
  // The environments, and which one each resource is in. Its answer holds the
  // projects too, and refreshes the list above through the cache.
  const { placement, error: placementError } = useWorkspacePlacement();
  const envGroups = useEnvGroups(ONCE);
  const blueprints = useBlueprints(ONCE);
  const webhooks = useWebhooks(ONCE);
  const sandboxGroups = useSandboxGroups();
  const buildSources = useBuildSourcesList();
  const placed = useMemo(
    () =>
      placement && {
        environments: placement.environments,
        environmentOf: placementIndex(placement.environments),
        projectNames: new Map(placement.projects.map((p) => [p.id, p.name])),
      },
    [placement],
  );

  /** The lists each heading's resources come from. */
  const lists: Record<SearchGroup, { loading: boolean; error?: unknown }[]> = {
    services: [services, databases, keyValues],
    projects: [projects],
    environments: [
      { loading: !placement && !placementError, error: placementError },
    ],
    envGroups: [envGroups],
    blueprints: [blueprints],
    webhooks: [webhooks],
    sandboxGroups: [sandboxGroups],
    buildSources: [buildSources],
  };
  /** Whether a heading, or any without one, is still on its first read. */
  const loading = (group?: SearchGroup) =>
    (group ? lists[group] : Object.values(lists).flat()).some(
      (list) => list.loading,
    );
  // A list that failed may hold the match (w39/m1). One the caller may not
  // read is a settled answer, not a missing one.
  const incomplete = Object.values(lists)
    .flat()
    .some(({ error }) => error && isTransientReadError(error));

  // The services and datastores as the resource tables show them, by id.
  const members = new Map(
    [
      ...services.services.map(toServiceRow),
      ...databases.databases.map(toDatabaseRow),
      ...keyValues.keyValues.map(toKeyValueRow),
    ].map((row) => [row.id, row]),
  );
  const membersUnread = lists.services.some(
    (list) => list.loading || list.error,
  );

  /** What a project or environment shows of the resources in it. */
  function rollUp(holder: {
    serviceIds: string[];
    databaseIds: string[];
    keyValueIds: string[];
  }) {
    const ids = [
      ...holder.serviceIds,
      ...holder.databaseIds,
      ...holder.keyValueIds,
    ];
    const rows = ids.flatMap((id) => members.get(id) ?? []);
    // A member in a list still on its way may be the newest, or the one that
    // needs attention.
    const unread = membersUnread && rows.length < ids.length;
    return {
      changedAt: newestDate(rows.map((row) => row.updatedAt)),
      neverChanged: unread ? undefined : t("common.topbarSearchNever"),
      // Render counts the datastores as services here too.
      place: t("common.topbarSearchServiceCount", { count: ids.length }),
      status: unread ? undefined : <ProjectHealth rows={rows} />,
    };
  }

  /** "project / environment", or its bare name while the project is unknown. */
  function pathOf(environment: EnvironmentView) {
    return [placed?.projectNames.get(environment.projectId), environment.name]
      .filter(Boolean)
      .join(" / ");
  }
  /** The path a resource is in, `none` in neither, nothing while unread. */
  function placeOf(kind: ProjectResourceFamily, id: string, none: string) {
    if (!placed) return undefined;
    const environment = placed.environmentOf(kind, id);
    return environment ? pathOf(environment) : none;
  }
  const ungrouped = t("common.topbarSearchUngrouped");

  const resources: PaletteResource[] = [
    ...services.services.map((service): PaletteResource => {
      // Per-type label + icon from the shared service-type helpers — the same
      // ones the detail header and resource table use — so the palette names a
      // Cron Job / Private Service by its kind (w4/049).
      const typeKey = deriveServiceType(service.type);
      const kind = t(SERVICE_TYPE_LABEL[typeKey]);
      return {
        group: "services",
        type: typeKey === "cron" ? "cronJob" : "server",
        id: service.id,
        name: shownName(service.name, service.id),
        // What a rename keeps: its host and a Blueprint's `name:` (w4/147).
        otherNames: [service.immutableName, service.slug],
        kindKeywords: [
          ...SERVICE_KEYWORDS[typeKey],
          ...ANY_SERVICE_KEYWORDS,
          t("common.topbarServiceResource").toLowerCase(),
          ...(service.runtime === "image" || service.runtime === "docker"
            ? [service.runtime]
            : []),
        ],
        changedAt: members.get(service.id)?.updatedAt,
        icon: SERVICE_TYPE_ICON[typeKey],
        kind,
        aka: originalName(service),
        place: placeOf("services", service.id, ungrouped),
        status: <ServiceStatusBadge service={service} />,
        // Canonical base per type — routing a static_site through
        // /services/<id> costs an extra bounce navigation.
        target: {
          to: `${serviceBaseForType(service.type)}/$serviceId`,
          params: { serviceId: service.id },
        },
      };
    }),
    ...databases.databases.map((database): PaletteResource => ({
      group: "services",
      type: "database",
      id: database.id,
      name: shownName(database.name, database.id),
      kindKeywords: [
        "postgres",
        "postgresql",
        "database",
        "databases",
        ...ANY_SERVICE_KEYWORDS,
      ],
      changedAt: members.get(database.id)?.updatedAt,
      icon: Database,
      kind: t("databases.resourceType"),
      place: placeOf("databases", database.id, ungrouped),
      status: <DatabaseStatusBadge database={database} />,
      target: {
        to: "/databases/$databaseId",
        params: { databaseId: database.id },
      },
    })),
    ...keyValues.keyValues.map((keyValue): PaletteResource => ({
      group: "services",
      type: "keyValue",
      id: keyValue.id,
      name: shownName(keyValue.name, keyValue.id),
      kindKeywords: [
        "key value",
        "redis",
        "valkey",
        "database",
        "databases",
        ...ANY_SERVICE_KEYWORDS,
      ],
      changedAt: members.get(keyValue.id)?.updatedAt,
      icon: KeyRound,
      kind: t("keyvalue.resourceType"),
      place: placeOf("keyvalues", keyValue.id, ungrouped),
      status: <KeyValueStatusBadge keyValue={keyValue} />,
      target: {
        to: "/keyvalue/$keyValueId",
        params: { keyValueId: keyValue.id },
      },
    })),
    ...projects.projects.map((project): PaletteResource => ({
      group: "projects",
      type: "projects",
      id: project.id,
      name: project.name,
      kindKeywords: ["project"],
      icon: FolderKanban,
      kind: t("common.topbarProjectResource"),
      ...rollUp(project),
      target: {
        to: "/project/$projectId",
        params: { projectId: project.id },
      },
    })),
    ...(placed?.environments ?? []).map((environment): PaletteResource => ({
      group: "environments",
      type: "environments",
      id: environment.id,
      // Its project's name labels it and does not find it, as on Render.
      name: environment.name,
      label: pathOf(environment),
      kindKeywords: ["environment"],
      icon: SquareStack,
      kind: t("environments.assignmentEnvironment"),
      ...rollUp(environment),
      target: {
        to: "/project/$projectId/environment/$environmentId",
        params: {
          projectId: environment.projectId,
          environmentId: environment.id,
        },
      },
    })),
    ...envGroups.groups.map((group): PaletteResource => ({
      group: "envGroups",
      type: "envGroups",
      id: group.id,
      name: group.name,
      kindKeywords: ["env group", "environment group"],
      changedAt: group.updatedAt,
      icon: Boxes,
      kind: t("envGroups.resourceType"),
      place: placeOf("envgroups", group.id, "—"),
      target: {
        to: "/env-groups/$groupId",
        params: { groupId: group.id },
      },
    })),
    ...blueprints.blueprints.map((blueprint): PaletteResource => ({
      group: "blueprints",
      type: "blueprints",
      id: blueprint.id,
      name: blueprint.name,
      kindKeywords: ["blueprint"],
      changedAt: blueprint.lastSync,
      icon: Layers,
      kind: t("blueprints.resourceType"),
      status: <BlueprintStatusBadge status={blueprint.status} />,
      target: {
        to: "/blueprints/$blueprintId",
        params: { blueprintId: blueprint.id },
      },
    })),
    ...webhooks.endpoints.map((webhook): PaletteResource => ({
      group: "webhooks",
      type: "webhooks",
      id: webhook.id,
      name: webhook.name,
      kindKeywords: [],
      changedAt: webhook.latestSentAt,
      neverChanged: t("common.topbarSearchNever"),
      icon: Webhook,
      kind: t("webhooks.detailKicker"),
      status: !webhook.enabled ? (
        <Badge variant="secondary">{t("webhooks.disabledBadge")}</Badge>
      ) : webhook.latestSentAt ? (
        <WebhookLatestBadge entry={webhook} />
      ) : undefined,
      target: { to: "/webhook/$webhookId", params: { webhookId: webhook.id } },
    })),
    ...sandboxGroups.groups.map((group): PaletteResource => ({
      group: "sandboxGroups",
      type: "sandboxGroups",
      id: group.id,
      name: group.name,
      kindKeywords: SANDBOX_GROUP_KEYWORDS,
      changedAt: group.updatedAt,
      icon: Box,
      kind: t("sandboxGroups.resourceType"),
      status: <SandboxGroupStatusBadge />,
      target: {
        to: "/sandbox-groups/$sandboxGroupId",
        params: { sandboxGroupId: group.id },
      },
    })),
    ...buildSources.buildSources.map((source): PaletteResource => ({
      group: "buildSources",
      type: "buildSources",
      id: source.id,
      name: source.name,
      details: [
        source.git?.repoUrl,
        source.git?.branch,
        source.image?.imageUrl,
      ],
      kindKeywords: [
        "build source",
        "build sources",
        "build reuse",
        "builds source",
        "builds sources",
        "builds reuse",
      ],
      changedAt: source.updatedAt,
      icon: Package,
      kind: t("buildSources.resourceType"),
      place: source.projectId
        ? placed?.projectNames.get(source.projectId)
        : "—",
      target: {
        to: "/build-sources/$buildSourceId",
        params: { buildSourceId: source.id },
      },
    })),
  ];

  return { resources, loading, incomplete };
}

/** The original name to show beside a renamed service, or undefined. */
function originalName(service: {
  name: string;
  immutableName?: string | null;
}): string | undefined {
  const original = service.immutableName ?? "";
  return original && original !== service.name ? original : undefined;
}

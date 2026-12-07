import { Link } from "@tanstack/react-router";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { ProjectView } from "@/features/projects/hooks/use-projects";
import { ResourceLink } from "@/features/projects/components/resource-link";
import type { ResourceRow } from "@/features/projects/types";

const NAME = "inline-block max-w-[15em] truncate align-bottom";
const LINK = `${NAME} font-medium underline underline-offset-4`;

/**
 * Render's words after a move:
 * - "Moved web into the Production environment of shop."
 * - "Moved web into a new project, shop."
 * - "Moved web into a new environment, staging."
 * - "Moved 3 services out of shop."
 * - "Moved web to be ungrouped." (when the source project is unknown)
 * A lone resource and the project link to their pages. Render calls every kind
 * a service here.
 */
export function MovedToast({
  rows,
  project,
  environment,
  created,
}: {
  rows: readonly ResourceRow[];
  /** The project moved into or out of; omitted when ungrouping from an unknown project. */
  project?: Pick<ProjectView, "id" | "name">;
  /** Where they went; left out when they left the project. */
  environment?: Pick<EnvironmentView, "name">;
  /** Set when the target project or environment was just created inline (w2/m814). */
  created?: "project" | "environment";
}) {
  const { t } = useTranslations();
  const [first, ...rest] = rows;
  if (!first) return null;
  const knownProject = project && project.name.trim() !== "" ? project : null;
  return withNodes(
    {
      name: <ResourceLink row={first} className={LINK} title={first.name} />,
      project: knownProject ? (
        <Link
          to="/project/$projectId"
          params={{ projectId: knownProject.id }}
          className={LINK}
          title={knownProject.name}
        >
          {knownProject.name}
        </Link>
      ) : null,
      environment: environment ? (
        <span className={NAME} title={environment.name}>
          {environment.name}
        </span>
      ) : null,
    },
    (values) => {
      const single = rest.length === 0;
      const params = single ? values : { ...values, count: rows.length };
      if (created === "project" && knownProject) {
        return single
          ? t("environments.movedServiceIntoNewProject", params)
          : t("environments.movedServicesIntoNewProject", params);
      }
      if (created === "environment" && environment) {
        return single
          ? t("environments.movedServiceIntoNewEnvironment", params)
          : t("environments.movedServicesIntoNewEnvironment", params);
      }
      if (environment && knownProject) {
        return single
          ? t("environments.movedServiceInto", params)
          : t("environments.movedServicesInto", params);
      }
      if (knownProject) {
        return single
          ? t("environments.movedServiceOut", params)
          : t("environments.movedServicesOut", params);
      }
      return single
        ? t("environments.movedServiceUngrouped", params)
        : t("environments.movedServicesUngrouped", params);
    },
  );
}

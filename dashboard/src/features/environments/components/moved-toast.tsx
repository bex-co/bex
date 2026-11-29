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
 * Render's words after a move: "Moved web into the Production environment of
 * shop." or "Moved 3 services out of shop.", a lone resource and the project
 * linked to their pages. Render calls every kind a service here.
 */
export function MovedToast({
  rows,
  project,
  environment,
}: {
  rows: readonly ResourceRow[];
  project: Pick<ProjectView, "id" | "name">;
  /** Where they went; left out when they left the project. */
  environment?: Pick<EnvironmentView, "name">;
}) {
  const { t } = useTranslations();
  const [first, ...rest] = rows;
  if (!first) return null;
  return withNodes(
    {
      name: <ResourceLink row={first} className={LINK} title={first.name} />,
      project: (
        <Link
          to="/project/$projectId"
          params={{ projectId: project.id }}
          className={LINK}
          title={project.name}
        >
          {project.name}
        </Link>
      ),
      environment: environment ? (
        <span className={NAME} title={environment.name}>
          {environment.name}
        </span>
      ) : null,
    },
    (values) => {
      if (rest.length === 0) {
        return environment
          ? t("environments.movedServiceInto", values)
          : t("environments.movedServiceOut", values);
      }
      const several = { ...values, count: rows.length };
      return environment
        ? t("environments.movedServicesInto", several)
        : t("environments.movedServicesOut", several);
    },
  );
}

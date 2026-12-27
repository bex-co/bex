import { Link } from "@tanstack/react-router";
import { ProjectHealth } from "@/features/projects/components/project-health";
import type { ResourceRow } from "@/features/projects/types";

export interface ProjectCardProps {
  id: string;
  name: string;
  rows: ResourceRow[];
}

/**
 * One project tile on the Overview page's project grid (Render parity: the
 * workspace homepage shows a card per project with a rolled-up health pill —
 * verified against a live Render workspace). Links to the project's own
 * page, `/project/$projectId`.
 */
export function ProjectCard({ id, name, rows }: ProjectCardProps) {
  return (
    <Link
      to="/project/$projectId"
      params={{ projectId: id }}
      className="flex flex-col gap-3 rounded-xl border p-5 transition-colors hover:bg-accent/50"
    >
      <span className="font-semibold">{name}</span>
      <ProjectHealth rows={rows} className="text-sm" />
    </Link>
  );
}

import { describe, expect, it } from "vitest";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";

const SRC_DIR = join(import.meta.dirname, "../..");
const GENERATED_TREE = join(SRC_DIR, "routeTree.gen.ts");

function generatedFullPaths(): string[] {
  const source = readFileSync(GENERATED_TREE, "utf8");
  const body = source.match(
    /export interface FileRoutesByFullPath \{([\s\S]*?)\n\}/,
  )?.[1];
  if (!body) throw new Error("FileRoutesByFullPath is missing");
  return [...body.matchAll(/^\s+["']([^"']+)["']:/gm)].map((match) => match[1]);
}

function ownerSource(owner: string): string {
  return readFileSync(join(SRC_DIR, owner), "utf8");
}

describe("route skeleton manifest (w5/m79)", () => {
  it("classifies every generated full path exactly once", () => {
    const generated = generatedFullPaths().sort();
    const classified = Object.keys(ROUTE_SKELETON_MANIFEST).sort();

    expect(classified).toEqual(generated);
    // 208: + the last step of an email sign-up, `/setup/password` (ADR075 D8).
    // 207 before it: + Render's invite links, `/team-invite/<code>` and `/org-invite/<code>` (w10/079).
    // 205 before them: + Render's project-scoped `/project/<id>/build-sources/new` (w22/113).
    // 204 before it: + Render's `/observability/<workspaceId>` alias (w2/128).
    // 203 before it: + Integrations › Observability, Render's `/observability` (w6/m1004).
    // 202 before it: + a static site's Compute, Disk, Scaling, Shell and Shell on an
    // instance, Render's `/static/<id>/…` pages (w4/840).
    // 196 before them: + a static site's Logs, Render's `/static/<id>/logs` (w4/828).
    // 195 before it: + a sandbox group's Credentials page (w6/m865).
    // 194 before it: + `/databases/new`, `/webhook/new`, and `/project/new` create-alias
    // redirects to `/new/database`, `/webhooks/new`, and `/?new=project`
    // (w3-routine/215).
    // 191 before them: + `/sandbox-groups/new` redirect alias to `/sandbox-group/new` (w3-routine/210).
    // 190 before it: - the `/new/<slug>` redirect, which Render routes nowhere, so it
    // draws the home page as `/$`; + `/new/team`, where Render draws its New
    // Workspace page (w1/244).
    // 190 before them: - the redirect at an environment's `…/new/<type>`, which Render
    // routes nowhere, so it draws the home page as `/$` (w1/183).
    // 191 before it: + a service's Shell on one instance, Render's `/shell/:instanceId` (w1/m691).
    // 190 before it: + Render's `/organization/$orgId/new/workspace` create page (`routes/organization.$orgId.new.workspace.tsx`, w3/157).
    // 189 before it: + Render's `/sandbox-group/new` create page (`routes/sandbox-group.new.tsx`, w3/156).
    // 188 before it: + Render's `/new` service-type chooser (`routes/new.index.tsx`, w3/154).
    // 187 before it: + Render's invoice, usage and pending-invoice view pages
    // (`/i/<id>/view/*`, `/usage/<id>/view/*`, `/pending-invoice/<m>/<y>/view/*`, w3/149).
    // 184 before them: + Render's `/select-repo`, `/project/<id>/environment/<env>/select-repo`,
    // and project-scoped create URLs without an environment (w3/148).
    // 178 before them: + `/services/` (home page) and `/jules` (→ `/settings#api-keys`);
    // `/$` now renders the home page too (w3/146).
    // 176 before them: + a Key Value instance's full-page `/plan` chooser (w3/127).
    // 175 before it: + an environment's create pages and their redirects (w1/m684).
    // 168 before them: + Render's plan pages, /billing/update-plan, its confirmation and
    // its preview (w3/m708).
    // 165 before them: + a service's and a static site's sub-path landing, and Render's
    // webhook Activity path (w3/m707).
    // 162 before them: + Render's environment group, sandbox group, organization, create
    // (`/new/…`, `/<slug>/new`, `/env-groups/new`), team settings, Network
    // Access, spend limit, `/resource/<id>` and build source Builds URLs
    // (w3/m705).
    // 150 before them: + Render's Create Blueprint page, `/blueprint/generate` (w3/m681).
    // 149 before it: + a Blueprint sync's page and Render's `/sync` with no id (w3/m678).
    // 147 before them: + an environment's settings page and its other pages'
    // landing on the project (w1/m683).
    // 145 before them: + a Blueprint's index, Resources, Syncs and Settings pages, its
    // sub-path landing and Render's `/blueprint/<id>` alias (w3/m677).
    // 139 before them: + a Postgres database's guided version-upgrade page (w3/m676).
    // 138 before it: + Render's environment URL on a project's page (w1/m682).
    // 137 before it: + a sandbox group's Sandboxes, Snapshots, Custom images and
    // Settings pages, and links by a sandbox's or a snapshot's id (w1/m658).
    // 131 before them: + a deploy's Confirm Rollback page under /services and /static
    // (w1/m646).
    // 129 before them: + a Key Value instance's index, Info, Logs and Metrics pages and
    // its sub-path landing (w3/m649).
    // 124 before them: + a Postgres database's index, Info, Logs, Metrics,
    // Plan, Apps and Recovery pages and its sub-path landing (w3/m641).
    // 116 before them: + /build-sources/$buildSourceId detail layout, Builds index,
    // Build Detail, Services, Environment, and Settings routes (w2/m614).
    // 110 before them: + /build-sources and /build-sources/new (w2/m613).
    // 209: + `/api/client-errors`, a server route.
    expect(classified).toHaveLength(209);
  });

  it("points every classification at a real route owner", () => {
    const missing = Object.entries(ROUTE_SKELETON_MANIFEST)
      .filter(
        ([, disposition]) => !existsSync(join(SRC_DIR, disposition.owner)),
      )
      .map(([path]) => path);

    expect(missing).toEqual([]);
  });

  it("requires every rendering route to own tailored pending geometry", () => {
    const offenders = Object.entries(ROUTE_SKELETON_MANIFEST).flatMap(
      ([path, disposition]) => {
        if (disposition.kind !== "render") return [];
        const source = ownerSource(disposition.owner);
        const pending = source.match(
          /pendingComponent:\s*([A-Za-z_$][\w$]*)/,
        )?.[1];

        // The workspace alias has no blocking loader: its component remains a
        // destination-shaped skeleton until it completes the redirect.
        if (path === "/w/$") {
          return source.includes("<WorkspaceAliasSkeleton") ? [] : [path];
        }
        if (!pending) return [path];
        return [
          "RoutePending",
          "ListPageSkeleton",
          "FormPageSkeleton",
        ].includes(pending)
          ? [path]
          : [];
      },
    );

    expect(offenders).toEqual([]);
  });

  it("keeps redirects, server handlers, and not-found routes skeleton-free", () => {
    const offenders = Object.entries(ROUTE_SKELETON_MANIFEST).flatMap(
      ([path, disposition]) => {
        if (disposition.kind === "render") return [];
        return /pendingComponent:\s*[A-Za-z_$]/.test(
          ownerSource(disposition.owner),
        )
          ? [path]
          : [];
      },
    );

    expect(offenders).toEqual([]);
  });

  it("points every section list at a real module", () => {
    const missing = Object.entries(ROUTE_SKELETON_MANIFEST).flatMap(
      ([path, disposition]) =>
        "sections" in disposition &&
        !existsSync(join(SRC_DIR, disposition.sections))
          ? [path]
          : [],
    );

    expect(missing).toEqual([]);
  });

  it("gives every other rendering shape a non-empty, duplicate-free region contract", () => {
    const offenders = Object.entries(ROUTE_SKELETON_MANIFEST).flatMap(
      ([path, disposition]) => {
        if (!("regions" in disposition)) return [];
        const regions: readonly string[] = disposition.regions;
        return regions.length === 0 || new Set(regions).size !== regions.length
          ? [path]
          : [];
      },
    );

    expect(offenders).toEqual([]);
  });
});

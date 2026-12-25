import {
  notFound,
  redirect,
  type ParsedLocation,
} from "@tanstack/react-router";

/**
 * Render dashboard URL scheme → bex canonical routes
 * (docs/render-artifacts/dashboard-routes.md). Render's API and its official
 * CLI mint `<dashboard>/{segment}/{id}` deep links (`/web/srv-…`, `/d/dpg-…`,
 * `/r/red-…`, `/blueprint/exs-…`); bex serves them as thin redirect aliases
 * onto the canonical `/services` / `/databases` / `/keyvalue` / `/blueprints`
 * routes. Every service segment
 * accepts any service id — the CLI falls back to `web` for unknown service
 * types, so segment↔type validation would break its links.
 */
const RENDER_ALIAS_TARGETS = {
  web: "/services",
  worker: "/services",
  pserv: "/services",
  static: "/services",
  cron: "/services",
  d: "/databases",
  r: "/keyvalue",
  blueprint: "/blueprints",
} as const;

export type RenderAliasSegment = keyof typeof RENDER_ALIAS_TARGETS;

/**
 * Where each segment's CREATE URL lands (w1/m45, w5/m47). Render's New menu puts
 * service creates under the type segment (`/web/new` … — live capture,
 * 2026-07-16), and bex's service create pages live at those same paths; the
 * generic `${target}/${rest}` join would send them to `/services/new`, and
 * `/d/new` to a NONEXISTENT `/databases/new` (bex's Postgres create page is
 * Render's `/new/database`, its Key Value one `/new/redis`, its Blueprint one
 * Render's `/blueprint/new`). Explicit
 * landings make the create shape a contract instead of an accident.
 */
export const RENDER_CREATE_LANDINGS: Record<RenderAliasSegment, string> = {
  web: "/web/new",
  worker: "/worker/new",
  pserv: "/pserv/new",
  static: "/static/new",
  cron: "/cron/new",
  d: "/new/database",
  r: "/new/redis",
  // Its own route (routes/blueprint.new.tsx) answers before the alias does.
  blueprint: "/blueprint/new",
};

/** Splat → path parts, tolerating a leading slash and empties — the one
 *  normalization every splat alias route shares. */
export function splatParts(splat: string | undefined): string[] {
  return (splat ?? "").split("/").filter(Boolean);
}

/**
 * Redirect a Render-shaped alias path to its bex canonical route, preserving
 * any sub-path (`/web/srv-x/deploys/dep-y` → `/services/srv-x/deploys/dep-y`)
 * plus the query string and hash. A bare segment with no id (`/web`) has no
 * Render meaning — send it to the workspace overview. `/{segment}/new` is the
 * segment's create URL (RENDER_CREATE_LANDINGS above).
 */
export function redirectRenderAlias(
  segment: RenderAliasSegment,
  splat: string | undefined,
  location: ParsedLocation,
): never {
  redirectPreservingSuffix(aliasPath(segment, splat), location);
}

/** The canonical path a Render alias segment's splat names (above). */
function aliasPath(segment: RenderAliasSegment, splat: string | undefined) {
  const rest = (splat ?? "").replace(/^\/+/, "");
  if (rest === "new") return RENDER_CREATE_LANDINGS[segment];
  return rest ? `${RENDER_ALIAS_TARGETS[segment]}/${rest}` : "/";
}

/**
 * Render's create slugs (w3/m705, w1/244): the one loader on its
 * `/:serviceTypeSlug/new`, `/project/:projectId/:serviceTypeSlug/new` and an
 * environment's `…/:serviceTypeSlug/new` (`cK` over the `sK` table in Render's
 * dashboard bundle, read 2026-12-07) draws a service type's own page, sends
 * these other names to their create pages, and anything else to its `/new`
 * chooser. Read case-insensitively.
 */
const RENDER_CREATE_SLUGS: Readonly<Record<string, string>> = {
  web: RENDER_CREATE_LANDINGS.web,
  worker: RENDER_CREATE_LANDINGS.worker,
  pserv: RENDER_CREATE_LANDINGS.pserv,
  static: RENDER_CREATE_LANDINGS.static,
  cron: RENDER_CREATE_LANDINGS.cron,
  "background-worker": "/worker/new",
  "background-workers": "/worker/new",
  blueprint: "/blueprint/new",
  blueprints: "/blueprint/new",
  database: "/new/database",
  postgres: "/new/database",
  postgresql: "/new/database",
  "env-group": "/new/env-group",
  "env-groups": "/new/env-group",
  kv: "/new/redis",
  "key-value": "/new/redis",
  redis: "/new/redis",
};

/**
 * Where Render's `/new` chooser ("Create a new Service") and unknown create
 * slugs land (`routes/new.index.tsx`, w3/154).
 */
export const RENDER_NEW_LANDING = "/new";

/** The create page one of Render's create slugs names, if it is one. */
export function renderCreateSlugPage(
  slug: string | undefined,
): string | undefined {
  return lookup(RENDER_CREATE_SLUGS, slug);
}

/** The create page Render's `/<slug>/new` opens (RENDER_CREATE_SLUGS). */
export function renderCreateSlugLanding(slug: string | undefined): string {
  return renderCreateSlugPage(slug) ?? RENDER_NEW_LANDING;
}

/** The service types' own create slugs (`web` in `/web/new`); Render's
 *  loader draws only these in place (its `template-create` chunk's check). */
const SERVICE_TYPE_SLUGS: ReadonlySet<string> = new Set([
  "web",
  "worker",
  "pserv",
  "static",
  "cron",
]);

/** Whether a slug, in lower case, is a service type's own. */
export function isServiceTypeSlug(name: string): boolean {
  return SERVICE_TYPE_SLUGS.has(name);
}

/** What a redirect carries over from the URL it leaves (`preserveSuffix`). */
export type CarriedSuffix = "query-and-hash" | "query" | "none";

/**
 * What Render's create slug loader keeps of the URL it answers (w1/244). A
 * service type's own slug as written is drawn in place, so the query and hash
 * stay. Another case of one is rewritten in place with the query
 * (`/WEB/new?x=1#h` → `/web/new?x=1`), and any other name opens its page
 * bare: the loader's request carries no hash, and its table's pages no query.
 */
export function createSlugSuffix(slug: string): CarriedSuffix {
  const name = slug.toLowerCase();
  if (!isServiceTypeSlug(name)) return "none";
  return name === slug ? "query-and-hash" : "query";
}

/**
 * The lower-case URL for another case of a service type's own slug
 * (`/WEB/new` → `/web/new`), which Render's loader rewrites in place with the
 * query. bex's router matches `/WEB/new` to `/web/new`'s page whatever the
 * case, so that page asks.
 */
export function createSlugCasePath(pathname: string): string | undefined {
  const slug = pathname.split("/")[1] ?? "";
  const name = slug.toLowerCase();
  return slug === name ? undefined : `/${name}/new`;
}

/** Throw the redirect Render's create slug loader answers `slug` with, to
 *  `path` (`createSlugSuffix`). */
export function redirectCreateSlug(
  path: string,
  slug: string,
  location: ParsedLocation,
): never {
  redirectPreservingSuffix(path, location, createSlugSuffix(slug));
}

/**
 * Where Render's `/select-repo` repository picker lands (w3/148): bex's
 * repository choice lives on each create form, so `?type=` opens the matching
 * create page (`?type=blueprint` → `/blueprint/new`, `?type=web` → `/web/new`,
 * …), and an absent or unknown type opens `RENDER_NEW_LANDING` (`/new`).
 */
export function selectRepoLanding(type: string | undefined): string {
  return renderCreateSlugLanding(type);
}

/**
 * A create page with the project chosen (w3/148, w3/156): Render's own pages
 * under a project without an environment (`/project/<id>/new/database`,
 * `/new/redis`, `/sandbox-group/new`) open bex's page with `?projectId=<id>`.
 */
export function projectPagePath(page: string, projectId: string): string {
  return withQuery(page, { projectId });
}

/**
 * Where Render's `/project/<id>/<slug>/new` leads (w3/148, w1/244). Render's
 * loader draws a service type's page there with the project chosen, which bex
 * opens as the type's create page with `?projectId=<id>` (`WEB` in lower
 * case), and sends every other name where the workspace's `/<slug>/new` does,
 * outside the project: `postgres` to `/new/database`, an unknown name to
 * `/new`.
 */
export function projectCreatePath(slug: string, projectId: string): string {
  const name = slug.toLowerCase();
  return isServiceTypeSlug(name)
    ? projectPagePath(`/${name}/new`, projectId)
    : renderCreateSlugLanding(slug);
}

/** Read a single query parameter from a raw href without depending on a route's
 *  `validateSearch` (redirect-only alias routes have none). */
export function searchParamFromHref(
  href: string,
  key: string,
): string | undefined {
  const queryAt = href.indexOf("?");
  if (queryAt < 0) return undefined;
  const hashAt = href.indexOf("#", queryAt);
  const raw =
    hashAt < 0 ? href.slice(queryAt + 1) : href.slice(queryAt + 1, hashAt);
  return new URLSearchParams(raw).get(key) ?? undefined;
}

export interface ProjectCreateSearch {
  projectId?: string;
}

/**
 * Search validator for create pages that accept `?projectId=` preselection
 * (`/new/database`, `/new/redis`, w3/148). Returns `undefined` when omitted or
 * rejected so TanStack Router never leaks raw invalid params.
 */
export function parseProjectCreateSearch(
  search: Record<string, unknown>,
): ProjectCreateSearch {
  const raw = search.projectId;
  return {
    projectId: typeof raw === "string" && raw.trim() !== "" ? raw.trim() : undefined,
  };
}

/** A case-insensitive own-key read: `constructor` names no create page. */
function lookup<T extends string>(
  table: Readonly<Record<string, T>>,
  key: string | undefined,
): T | undefined {
  const name = key?.toLowerCase();
  return name !== undefined && Object.hasOwn(table, name)
    ? table[name]
    : undefined;
}

/**
 * Render's environment group, `/env-group/<evg-id>` (w3/m705): bex's
 * `/env-groups/<evg-id>`. Render's group has one page, so a sub-path lands on
 * it; `new` is Render's create slug. No id names nothing.
 */
export function envGroupAliasPath([id]: string[]): string | undefined {
  if (!id) return undefined;
  return id === "new"
    ? renderCreateSlugLanding("env-group")
    : `/env-groups/${id}`;
}

/** Render's sandbox drawer tabs → bex's (`configurations` is Render's
 *  Details, w1/m757 added Logs, w8-routine/m991 Shell). Render's drawer has no
 *  Snapshots tab since 2026-12-24, so a `snapshots` link opens Events, as any
 *  unknown tab does on Render (w8-routine/503). A Logs link's `r` (its range)
 *  rides along in the query. */
const SANDBOX_DRAWER_TAB: Readonly<Record<string, string>> = {
  logs: "logs",
  shell: "shell",
  configurations: "details",
};

/** Render's image drawer tabs → bex's (`builds` is Render's Versions, which
 *  bex opens with no tab). A version's `?version=<id>` rides along in the
 *  query (w22/066). */
const IMAGE_DRAWER_TAB: Readonly<Record<string, string>> = {
  details: "details",
  sandboxes: "sandboxes",
};

/** `path` with the set values of `query` as its search string. */
function withQuery(
  path: string,
  query: Record<string, string | undefined>,
): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value) params.set(key, value);
  }
  const search = params.toString();
  return search ? `${path}?${search}` : path;
}

/**
 * Render's sandbox group pages, `/sandbox-group/<sbg-id>/…` (w3/m705,
 * docs/render-artifacts/sandbox-groups.md): bex's `/sandbox-groups/<sbg-id>`
 * pages, with a drawer as its page's search parameter (w1/m658). Sandboxes is
 * the index (`sandboxes/<sbx-id>[/<tab>]` opens that sandbox's drawer),
 * `credentials` the Credentials page (w6/m865), `snapshots[/<snp-id>]` the
 * Snapshots page, `images[/<name>[/<tab>]]` Images and an image's
 * drawer (`builds/…` is Render's redirect to it, w6/283), `settings` Settings, and an unknown sub-path the index.
 * `/sandbox-group/new`
 * is served directly by `routes/sandbox-group.new.tsx` (w3/156); any extra
 * sub-path under `new` lands there too. No id names nothing.
 */
export function sandboxGroupAliasPath([id, page, child, tab]: string[]):
  string | undefined {
  if (!id) return undefined;
  if (id === "new") return "/sandbox-group/new";
  const base = `/sandbox-groups/${id}`;
  switch (page) {
    case "sandboxes":
      return withQuery(base, {
        sandbox: child,
        tab: child ? lookup(SANDBOX_DRAWER_TAB, tab) : undefined,
      });
    case "snapshots":
      return withQuery(`${base}/snapshots`, { snapshot: child });
    case "images":
    case "builds":
      return withQuery(`${base}/images`, {
        image: child,
        tab: child ? lookup(IMAGE_DRAWER_TAB, tab) : undefined,
      });
    case "credentials":
      return `${base}/credentials`;
    case "settings":
      return `${base}/settings`;
    default:
      return base;
  }
}

/**
 * Render's organization pages, `/organization/<org-id>/…` (w3/m705): bex's
 * `/org/<org-id>/…`, which refuses an org the caller is not in. Workspaces is
 * Render's page for the bare id and any other sub-path.
 * `/organization/<org-id>/new/workspace` is served directly by
 * `routes/organization.$orgId.new.workspace.tsx` (w3/157); any extra sub-path
 * under `new/workspace` lands there too. `billing` needs the org's primary
 * workspace and is the route's own. No id names nothing.
 */
export function organizationAliasPath([id, page, sub]: string[]):
  string | undefined {
  if (!id) return undefined;
  const base = `/org/${id}`;
  if (page === "members" || page === "settings") return `${base}/${page}`;
  if (page === "new" && sub === "workspace") {
    return `/organization/${id}/new/workspace`;
  }
  return `${base}/workspaces`;
}

export type WorkspacePlanPagePath =
  | "/billing/update-plan"
  | "/billing/update-plan-confirm"
  | "/billing/update-plan-preview";

/** Render's plan pages under a workspace's billing (w3/m708). */
const WORKSPACE_PLAN_PAGES: Readonly<Record<string, WorkspacePlanPagePath>> = {
  "update-plan": "/billing/update-plan",
  "update-plan-confirm": "/billing/update-plan-confirm",
  "update-plan-preview": "/billing/update-plan-preview",
};

/** The plan page `/w/<tea-id>/billing/<page>` names, if it names one. */
export function workspacePlanPagePath(
  sub: string | undefined,
  page: string | undefined,
): WorkspacePlanPagePath | undefined {
  return sub === "billing" &&
    page !== undefined &&
    Object.hasOwn(WORKSPACE_PLAN_PAGES, page)
    ? WORKSPACE_PLAN_PAGES[page]
    : undefined;
}

export type WorkspaceAliasLanding = "/" | "/billing" | "/workspace/settings";

/**
 * The bex landing for each Render workspace sub-page under `/w/<tea-id>/…`
 * (`routes/w.$.tsx`, w3/169). Billing (including Render's plan pages under
 * `/billing/…`) lands on `/billing`, the bare workspace root is the overview,
 * and settings or any unknown sub-page falls back to `/workspace/settings`.
 */
export function workspaceAliasLanding(
  sub: string | undefined,
): WorkspaceAliasLanding {
  if (sub === undefined) return "/";
  if (sub === "billing") return "/billing";
  return "/workspace/settings";
}

/**
 * Whether `pathname` is under `/w`, whose route selects the workspace it names
 * once it mounts. A wall for the workspace being left must let it mount, or
 * the wall would hold the person in that workspace.
 */
export function isWorkspaceAliasPath(pathname: string): boolean {
  return pathname === "/w" || pathname.startsWith("/w/");
}

/**
 * The canonical page path a workspace or organization alias opens while
 * `WorkspaceAliasSkeleton` is on screen (`routes/organization.$.tsx`,
 * `routes/w.$.tsx`, w3/169), so the topbar breadcrumb titles the frame as the
 * destination page does instead of falling back to `common.appName`.
 */
export function workspaceAliasLandingPath(
  pathname: string,
): WorkspaceAliasLanding | WorkspacePlanPagePath | undefined {
  if (pathname.startsWith("/organization/")) {
    const [orgId, page] = splatParts(pathname.slice("/organization/".length));
    return orgId && page === "billing" ? "/billing" : undefined;
  }
  if (isWorkspaceAliasPath(pathname)) {
    const parts = splatParts(pathname.slice("/w".length));
    if (parts.length === 0 || parts[0] === "settings") {
      return "/workspace/settings";
    }
    return (
      workspacePlanPagePath(parts[1], parts[2]) ??
      workspaceAliasLanding(parts[1])
    );
  }
  return undefined;
}

/** Render ids are a prefix, a hyphen and 20 characters; Render's redirector
 *  sends a shorter one home. */
const RENDER_ID_LENGTH = 24;

/** The id prefixes Render's `/resource/<id>` redirector reads (its `strings`
 *  chunk), with bex's own `blp-` for a Blueprint linked before `exs-`
 *  (w2/m269). Each names the alias segment whose route serves it. */
const RESOURCE_SEGMENTS = {
  srv: "web",
  crn: "web",
  dpg: "d",
  red: "r",
  exs: "blueprint",
  blp: "blueprint",
} as const satisfies Readonly<Record<string, RenderAliasSegment>>;

type ResourceSegmentPrefix = keyof typeof RESOURCE_SEGMENTS;

/** Known prefixes `/resource/<id>` resolves via GraphQL before redirecting
 *  (w3/159, matching Render's `ResourceRedirector`). */
export type ResourceRedirectPrefix =
  | ResourceSegmentPrefix
  | "whk"
  | "evg"
  | "sbg"
  | "sbx"
  | "snp"
  | "bds";

export type ResourceRedirectTarget =
  | {
      outcome: "lookup";
      prefix: ResourceRedirectPrefix;
      id: string;
      rest: string[];
      path: string;
    }
  | { outcome: "home" }
  | { outcome: "not-found" };

/** Render's workflow ids: the redirector reads them, bex has none
 *  (DO_NOT_DO: Workflows & tasks). */
const WORKFLOW_PREFIXES = new Set(["wfl", "tsk", "trn", "flw", "frn"]);

/**
 * Classify Render's `/resource/<id>[/<sub-path>]` (w3/m705, w3/159; its
 * `ResourceRedirector`):
 * - a known bex prefix with a full-length id yields `{ outcome: "lookup", … }`
 *   so the route reads the id before redirecting (or draws "`<Label>` not
 *   found" / Access denied at `/resource/<id>`).
 * - a workflow id names nothing bex has (`not-found`).
 * - a project's id, an unknown prefix, and a short/malformed id go `home`,
 *   as on Render.
 */
export function resourceRedirectTarget([id = "", ...rest]: string[]):
  ResourceRedirectTarget {
  const dash = id.indexOf("-");
  const prefix = dash > 0 ? id.slice(0, dash) : "";
  const sub = rest.join("/");
  if (id.length >= RENDER_ID_LENGTH) {
    // Render matches a prefix case-sensitively (`startsWith("srv-")`).
    if (Object.hasOwn(RESOURCE_SEGMENTS, prefix)) {
      const key = prefix as ResourceSegmentPrefix;
      return {
        outcome: "lookup",
        prefix: key,
        id,
        rest,
        path: aliasPath(RESOURCE_SEGMENTS[key], sub ? `${id}/${sub}` : id),
      };
    }
    switch (prefix) {
      case "whk":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: sub ? `/webhook/${id}/${sub}` : `/webhook/${id}`,
        };
      case "evg":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: envGroupAliasPath([id])!,
        };
      case "sbg":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: sandboxGroupAliasPath([id, ...rest])!,
        };
      case "sbx":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: `/sandboxes/${id}`,
        };
      case "bds":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: sub ? `/build-sources/${id}/${sub}` : `/build-sources/${id}`,
        };
      case "snp":
        return {
          outcome: "lookup",
          prefix,
          id,
          rest,
          path: `/sandbox-snapshots/${id}`,
        };
    }
    if (WORKFLOW_PREFIXES.has(prefix)) return { outcome: "not-found" };
  }
  return { outcome: "home" };
}

/**
 * Redirect to an alias's landing with the query and hash kept, or show the
 * not-found page when the URL names nothing (`/env-group` with no id).
 */
export function redirectOrNotFound(
  path: string | undefined,
  location: ParsedLocation,
): never {
  if (path === undefined) throw notFound();
  redirectPreservingSuffix(path, location);
}

/**
 * Combine `path` with the incoming query string and hash (the alias contract:
 * `/web/srv-x/logs?level=error` keeps its filter). A landing that already
 * carries its own query (`/?new=project`) folds the incoming one in with `&`;
 * one that names its own section (`/workspace/settings#build-pipeline`) keeps
 * it, after the query. `carry` drops the incoming hash (`query`) or both
 * (`none`), as a loader redirect on Render does (`createSlugSuffix`).
 */
export function preserveSuffix(
  path: string,
  incomingHref: string,
  carry: CarriedSuffix = "query-and-hash",
): string {
  const [landing, landingHash] = splitHash(path);
  // The suffix starts at the href's first `?` or `#`, which a path cannot
  // hold unencoded; slicing at the pathname's length misses it whenever the
  // href encodes a character the decoded pathname spells out (`%20`).
  const at = carry === "none" ? -1 : incomingHref.search(/[?#]/);
  const [query, incomingHash] = splitHash(at < 0 ? "" : incomingHref.slice(at));
  const hash = carry === "query-and-hash" ? incomingHash : undefined;
  let joined = query;
  if (query.startsWith("?") && landing.includes("?")) {
    // Keys the landing URL sets itself (e.g. `projectId`, `new`) win over any
    // duplicate in the incoming query.
    const landingParams = new URLSearchParams(
      landing.slice(landing.indexOf("?") + 1),
    );
    const incoming = new URLSearchParams(query.slice(1));
    for (const key of landingParams.keys()) incoming.delete(key);
    const rest = incoming.toString();
    joined = rest ? `&${rest}` : "";
  }
  const section = landingHash ?? hash;
  return `${landing}${joined}${section === undefined ? "" : `#${section}`}`;
}

/**
 * Throw a replace-redirect to `path`, carrying the incoming query string and
 * hash along, or as much of them as `carry` says (`preserveSuffix`).
 */
export function redirectPreservingSuffix(
  path: string,
  location: ParsedLocation,
  carry: CarriedSuffix = "query-and-hash",
): never {
  throw redirect({
    href: preserveSuffix(path, location.href, carry),
    replace: true,
  });
}

/** `a#b` → [`a`, `b`]; no `#` → [`a`, undefined]. */
function splitHash(href: string): [string, string | undefined] {
  const at = href.indexOf("#");
  return at < 0 ? [href, undefined] : [href.slice(0, at), href.slice(at + 1)];
}

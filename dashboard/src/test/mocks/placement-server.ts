import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { codedGraphQLError } from "@/test/mocks/apollo";
import type { DatabaseView } from "@/features/databases/types";
import type { KeyValueView } from "@/features/keyvalue/types";
import type { ServiceView } from "@/features/services/types";

const FIELDS = ["serviceIds", "databaseIds", "keyValueIds"] as const;
type Field = (typeof FIELDS)[number];
type Members = Record<Field, string[]>;

interface Environment extends Members {
  name: string;
  projectId: string;
  envGroupIds: string[];
  protectedStatus: string;
  networkIsolationEnabled: boolean;
}

/** What a write answers instead of its result: `error` refuses it and changes
 *  nothing, `lost` applies it, and `after` applies it to only that many of the
 *  arriving ids; the last two then fail. */
export type Interception =
  { error: Error } | { lost: true } | { after: number; reply?: Error };

const isWrite = (op: string) =>
  op.startsWith("Set") || op === "MoveEnvironmentResources";

const WRITES: Record<string, { on: "environment" | "project"; field: Field }> =
  {
    SetEnvironmentServices: { on: "environment", field: "serviceIds" },
    SetEnvironmentDatabases: { on: "environment", field: "databaseIds" },
    SetEnvironmentKeyValues: { on: "environment", field: "keyValueIds" },
    SetProjectServices: { on: "project", field: "serviceIds" },
    SetProjectDatabases: { on: "project", field: "databaseIds" },
    SetProjectKeyValues: { on: "project", field: "keyValueIds" },
  };

/** bex-api's refusal of a project write that adds a resource in none of the
 *  project's environments (w1/m764). */
export const PROJECT_MEMBER_NEEDS_ENVIRONMENT =
  "PROJECT_MEMBER_NEEDS_ENVIRONMENT";

/**
 * A workspace's placement as bex-api keeps it, behind a real Apollo client: a
 * resource is in at most one project and one of its environments, a write
 * replaces a whole member list, and one leaving a project leaves its
 * environment. Since w1/m764 a member an environment's list drops leaves the
 * project too, and a project's list refuses, writing nothing, to add a
 * resource that is in none of its environments. Every request is in `log`,
 * in order.
 */
export function placementServer() {
  const projects: Record<string, { name: string } & Members> = {};
  const environments: Record<string, Environment> = {};
  const envGroups: Record<
    string,
    { name: string; environmentId: string | null; serviceLinks: string[] }
  > = {};
  const sandboxGroups: Record<string, string | null> = {};
  const ungrouped = blank();
  const log: Array<{ op: string; vars: Record<string, unknown> }> = [];
  const held: Array<{ op: string; go: () => void }> = [];
  const server = {
    projects,
    environments,
    envGroups,
    sandboxGroups,
    ungrouped,
    log,
    /**
     * Operations kept waiting until `release`. A held write has not been
     * applied; a held read already has its answer, from when it was sent.
     */
    hold: new Set<string>(),
    waiting: (op: string) => held.filter((request) => request.op === op).length,
    release(op: string) {
      server.hold.delete(op);
      for (const request of held.splice(0)) {
        if (request.op === op) request.go();
        else held.push(request);
      }
    },
    /** Decides how a write, or a read, fails. */
    intercept: (_op: string, _vars: Record<string, unknown>) =>
      undefined as Interception | undefined,
    /** Adds a project, with the resources it holds in no environment (what
     *  a read may still return; no write makes one since w1/m764). */
    project(id: string, members: Partial<Members> = {}) {
      projects[id] = { name: id, ...blank(), ...members };
    },
    /** Adds an environment; its members join its project. */
    environment(id: string, projectId: string, own: Partial<Environment> = {}) {
      environments[id] = {
        name: id,
        projectId,
        ...blank(),
        envGroupIds: [],
        protectedStatus: "unprotected",
        networkIsolationEnabled: false,
        ...own,
      };
      for (const field of FIELDS) {
        projects[projectId][field].push(...environments[id][field]);
      }
    },
    /** The writes sent so far, as `[operation, ids]`. */
    writes: () =>
      log
        .filter(({ op }) => isWrite(op))
        .map(({ op, vars }) => [
          op,
          vars.resourceIds ??
            vars.serviceIds ??
            vars.databaseIds ??
            vars.keyValueIds ??
            vars.id,
        ]),
    client: () =>
      new ApolloClient({ link, cache: new InMemoryCache(apolloCacheConfig) }),
  };

  function blank(): Members {
    return { serviceIds: [], databaseIds: [], keyValueIds: [] };
  }
  const without = (holder: Members, field: Field, ids: string[]) => {
    holder[field] = holder[field].filter((id) => !ids.includes(id));
  };

  function replace(
    on: "environment" | "project",
    field: Field,
    id: string,
    wanted: string[],
  ) {
    const target = on === "environment" ? environments[id] : projects[id];
    const dropped = target[field].filter((member) => !wanted.includes(member));
    for (const environment of Object.values(environments)) {
      if (environment === target) continue;
      const foreign = on === "environment" || environment.projectId !== id;
      without(environment, field, foreign ? wanted : dropped);
    }
    const home = on === "environment" ? environments[id].projectId : id;
    for (const [projectId, project] of Object.entries(projects)) {
      if (projectId !== home) without(project, field, wanted);
    }
    if (on === "environment") {
      const project = projects[home];
      project[field] = [...new Set([...project[field], ...wanted])];
      // What the environment's list drops leaves the project too.
      without(project, field, dropped);
    }
    target[field] = [...wanted];
  }

  const projectAnswer = (id: string) => ({
    __typename: "Project",
    id,
    ownerId: "tea-test",
    createdAt: "2026-11-01T00:00:00Z",
    environmentIds: Object.keys(environments).filter(
      (environmentId) => environments[environmentId].projectId === id,
    ),
    ...structuredClone(projects[id]),
  });
  const environmentAnswer = (id: string) => ({
    __typename: "Environment",
    id,
    ownerId: "tea-test",
    createdAt: "2026-11-01T00:00:00Z",
    ipAllowList: ["0.0.0.0/0"],
    ipAllowListEntries: [
      {
        __typename: "IPAllowListEntry",
        cidrBlock: "0.0.0.0/0",
        description: "",
      },
    ],
    ipAllowListProxiedDomains: [],
    ...structuredClone(environments[id]),
  });
  const sandboxGroupAnswer = (id: string) => ({
    __typename: "SandboxGroup",
    id,
    name: id,
    region: "oregon",
    dataCenter: {
      __typename: "DataCenter",
      id: "fsn1",
      name: "Falkenstein, Germany",
    },
    isDefault: false,
    environmentId: sandboxGroups[id],
    concurrencyLimit: 1,
    ownerId: "tea-test",
    createdAt: "2026-11-01T00:00:00Z",
    updatedAt: "2026-11-01T00:00:00Z",
  });

  function read(op: string, vars: Record<string, unknown>) {
    switch (op) {
      case "Environments":
        return {
          environments: Object.keys(environments)
            .filter((id) => environments[id].projectId === vars.projectId)
            .map(environmentAnswer),
        };
      case "Project":
        return { project: projectAnswer(vars.id as string) };
      case "Projects":
        return { projects: Object.keys(projects).map(projectAnswer) };
      case "EnvGroupScopeIndex":
        return {
          projects: Object.keys(projects).map(projectAnswer),
          workspaceEnvironments:
            Object.keys(environments).map(environmentAnswer),
          envGroups: Object.entries(envGroups).map(([id, group]) => ({
            __typename: "EnvGroup",
            id,
            serviceLinks: group.serviceLinks,
          })),
        };
      case "EnvGroups":
        return {
          envGroups: Object.entries(envGroups).map(([id, group]) => ({
            __typename: "EnvGroup",
            id,
            ...group,
            ownerId: "tea-test",
            createdAt: "2026-11-01T00:00:00Z",
            updatedAt: "2026-11-01T00:00:00Z",
            revision: 1,
            availability: null,
            envVars: [],
            secretFiles: [],
          })),
        };
      case "SandboxGroups":
        return {
          sandboxGroups: Object.keys(sandboxGroups).map(sandboxGroupAnswer),
        };
      default:
        throw new Error(`unexpected operation ${op}`);
    }
  }

  function write(op: string, vars: Record<string, unknown>, after?: number) {
    const id = vars.id as string;
    const root = `${op[0].toLowerCase()}${op.slice(1)}`;
    if (op === "MoveEnvironmentResources") {
      const targetId = vars.environmentId as string;
      const target = environments[targetId];
      const added = blank();
      const holders = [...Object.values(projects), ungrouped];
      for (const resource of (vars.resourceIds as string[]).slice(0, after)) {
        if (Object.hasOwn(sandboxGroups, resource)) {
          sandboxGroups[resource] = targetId;
          continue;
        }
        const field = FIELDS.find((field) =>
          holders.some((holder) => holder[field].includes(resource)),
        );
        if (field === undefined)
          throw new Error(`unknown resource ${resource}`);
        added[field].push(resource);
      }
      for (const field of FIELDS) {
        if (added[field].length === 0) continue;
        replace("environment", field, targetId, [
          ...new Set([...target[field], ...added[field]]),
        ]);
        without(ungrouped, field, added[field]);
      }
      return { [root]: { __typename: "Environment", id: targetId } };
    }
    if (op === "SetSandboxGroupEnvironment") {
      sandboxGroups[id] = vars.environmentId as string | null;
      return { [root]: sandboxGroupAnswer(id) };
    }
    const { on, field } = WRITES[op];
    const current = (on === "environment" ? environments : projects)[id][field];
    const wanted = vars[field] as string[];
    const arriving = wanted.filter((member) => !current.includes(member));
    if (on === "project") {
      const placed = Object.values(environments)
        .filter((environment) => environment.projectId === id)
        .flatMap((environment) => environment[field]);
      if (arriving.some((member) => !placed.includes(member))) {
        throw codedGraphQLError(
          PROJECT_MEMBER_NEEDS_ENVIRONMENT,
          {},
          "a resource joins a project through one of its environments",
        );
      }
    }
    const late = after === undefined ? [] : arriving.slice(after);
    replace(
      on,
      field,
      id,
      wanted.filter((member) => !late.includes(member)),
    );
    return {
      [root]: on === "environment" ? environmentAnswer(id) : projectAnswer(id),
    };
  }

  const link = new ApolloLink(
    (operation) =>
      new Observable((subscriber) => {
        const op = operation.operationName ?? "";
        const vars = structuredClone(operation.variables) as Record<
          string,
          unknown
        >;
        log.push({ op, vars });
        const failure = server.intercept(op, vars);
        if (failure && "error" in failure) {
          subscriber.error(failure.error);
          return;
        }
        const seen = isWrite(op) ? null : read(op, vars);
        const go = () => {
          let data;
          try {
            data =
              seen ??
              write(
                op,
                vars,
                failure && "after" in failure ? failure.after : undefined,
              );
          } catch (refusal) {
            subscriber.error(refusal);
            return;
          }
          if (failure) {
            subscriber.error(
              ("reply" in failure ? failure.reply : undefined) ??
                new Error("Failed to fetch"),
            );
            return;
          }
          subscriber.next({ data });
          subscriber.complete();
        };
        if (server.hold.has(op)) held.push({ op, go });
        else go();
      }),
  );

  return server;
}

/** List rows as the dashboard's hooks hand them over, named by their ids. */
export const serviceViews = (...ids: string[]) =>
  ids.map(
    (id) =>
      ({
        id,
        name: id,
        type: "web_service",
        createdAt: null,
      }) as unknown as ServiceView,
  );
export const databaseViews = (...ids: string[]) =>
  ids.map(
    (id) => ({ id, name: id, createdAt: null }) as unknown as DatabaseView,
  );
export const keyValueViews = (...ids: string[]) =>
  ids.map(
    (id) => ({ id, name: id, createdAt: null }) as unknown as KeyValueView,
  );

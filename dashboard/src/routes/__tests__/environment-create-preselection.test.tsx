import { Suspense, type ComponentType } from "react";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

// w1/m684: each create page under an environment opens with that URL's
// project and environment chosen. The real route components render; each page
// is a stub that shows the props it was given.
const at = vi.hoisted(() => ({
  params: {} as Record<string, string>,
  pathname: "",
}));
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  createFileRoute: () => (options: object) => ({
    options,
    useParams: () => at.params,
    useMatch: () => ({ pathname: at.pathname }),
  }),
}));

const stub = vi.hoisted(() => (name: string) => (props: object) => (
  <pre data-testid={name}>{JSON.stringify(props)}</pre>
));
vi.mock("@/features/services/pages/new-service-page", () => ({
  NewServicePage: stub("service"),
}));
vi.mock("@/features/databases/pages/new-database-page", () => ({
  NewDatabasePage: stub("database"),
}));
vi.mock("@/features/keyvalue/pages/new-key-value-page", () => ({
  NewKeyValuePage: stub("keyvalue"),
}));
vi.mock("@/features/env-groups/pages/new-env-group-page", () => ({
  NewEnvGroupPage: stub("env-group"),
}));

import { Route as ServiceRoute } from "../project.$projectId_.environment.$environmentId.$serviceTypeSlug.new";
import { Route as DatabaseRoute } from "../project.$projectId_.environment.$environmentId.new.database";
import { Route as KeyValueRoute } from "../project.$projectId_.environment.$environmentId.new.redis";
import { Route as EnvGroupRoute } from "../project.$projectId_.environment.$environmentId.new.env-group";

// A saved link's historical id, which the forms know by its public spelling.
const LEGACY = "env-0123456789abcdefghij";
const PUBLIC = "evm-0123456789abcdefghij";

async function propsOf(
  route: { options: { component?: unknown } },
  name: string,
  suffix: string,
) {
  at.params = { projectId: "prj-1", environmentId: LEGACY };
  at.pathname = `/project/prj-1/environment/${LEGACY}${suffix}`;
  const Component = route.options.component as ComponentType & {
    preload?: () => Promise<unknown>;
  };
  // A route's component is a lazy chunk: load it before it renders.
  await Component.preload?.();
  render(
    <Suspense>
      <Component />
    </Suspense>,
  );
  return JSON.parse((await screen.findByTestId(name)).textContent!) as unknown;
}

describe("environment create pages' preselection", () => {
  it.each([
    ["/web/new", "web_service"],
    ["/pserv/new", "private_service"],
    ["/worker/new", "background_worker"],
    ["/cron/new", "cron_job"],
    ["/static/new", "static_site"],
  ])("%s opens the %s form in its environment", async (suffix, serviceType) => {
    expect(await propsOf(ServiceRoute, "service", suffix)).toEqual({
      serviceType,
      search: { projectId: "prj-1", environmentId: PUBLIC },
    });
  });

  it("opens Postgres and Key Value in their environment", async () => {
    const chosen = { initialProjectId: "prj-1", initialEnvironmentId: PUBLIC };
    expect(await propsOf(DatabaseRoute, "database", "/new/database")).toEqual(
      chosen,
    );
    expect(await propsOf(KeyValueRoute, "keyvalue", "/new/redis")).toEqual(
      chosen,
    );
  });

  it("creates an env group in its environment", async () => {
    expect(await propsOf(EnvGroupRoute, "env-group", "/new/env-group")).toEqual(
      { scope: { projectId: "prj-1", environmentId: PUBLIC } },
    );
  });
});

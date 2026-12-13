import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { render, screen, within } from "@testing-library/react";
import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  type AnyRoute,
} from "@tanstack/react-router";
import { ServerError } from "@apollo/client/errors";
import {
  heldLink,
  organization,
  refusal,
  scriptedClient,
} from "@/features/organizations/__tests__/org-fixtures";
import { Route as ResourceAliasRoute } from "../resource.$";

vi.mock("@/common/components/dashboard-layout", () => ({
  DashboardLayout: ({ children }: { children: ReactNode }) => (
    <main>{children}</main>
  ),
}));

// w3/159: Render's `/resource/<id>` (`ResourceRedirector`) resolves a
// known-prefix id before redirecting: a found id redirects with sub-path,
// query and hash kept; a dead id keeps `/resource/<id>` and draws Render's
// "`<Label>` not found" with Return home alone; a refused id draws Access
// denied (with join hint); any other error, an unknown prefix, and a short id
// redirect home.

const TAIL = "dddddddddddddddddddd";
const idOf = (prefix: string) => `${prefix}-${TAIL}`;

const SRV = idOf("srv");
const CRN = idOf("crn");
const DPG = idOf("dpg");
const RED = idOf("red");
const EVG = idOf("evg");
const SBG = idOf("sbg");
const SBX = idOf("sbx");
const SNP = idOf("snp");
const EXS = idOf("exs");
const BLP = idOf("blp");
const WHK = idOf("whk");
const BDS = idOf("bds");

type ScriptHandlers = Parameters<typeof scriptedClient>[0];

function createResourceTestRouter(
  href: string,
  script: ReturnType<typeof scriptedClient>,
  workspaceId: string | null = "tea-mine",
) {
  const root = createRootRoute();
  const resource = createRoute({
    getParentRoute: () => root,
    path: "/resource/$",
    beforeLoad: ResourceAliasRoute.options.beforeLoad as never,
    loader: ResourceAliasRoute.options.loader as never,
    component: ResourceAliasRoute.options.component!,
  }) as unknown as AnyRoute;
  const home = createRoute({
    getParentRoute: () => root,
    path: "/",
    component: () => <div>landed:/</div>,
  }) as unknown as AnyRoute;
  const catchAll = createRoute({
    getParentRoute: () => root,
    path: "/$",
    component: () => <div>landed:other</div>,
  }) as unknown as AnyRoute;
  return createRouter({
    routeTree: root.addChildren([resource, home, catchAll]),
    history: createMemoryHistory({ initialEntries: [href] }),
    defaultNotFoundComponent: () => <div>not-found</div>,
    context: {
      client: script.client as never,
      session: {} as never,
      workspaceId,
    },
  });
}

async function visitResource(
  href: string,
  handlers: ScriptHandlers = {},
  workspaceId: string | null = "tea-mine",
) {
  const script = scriptedClient(handlers);
  const router = createResourceTestRouter(href, script, workspaceId);
  await router.load();
  render(<RouterProvider router={router} />, { wrapper: script.wrapper });
  return { router, script };
}

function fullHref(router: {
  state: { location: { pathname: string; searchStr: string; hash: string } };
}) {
  const { pathname, searchStr, hash } = router.state.location;
  return `${pathname}${searchStr}${hash ? `#${hash}` : ""}`;
}

function stateRegion() {
  const region = document.querySelector<HTMLElement>("[data-resource-state]");
  if (!region) throw new Error("no resource state drawn");
  return within(region);
}

describe("/resource/<id> redirector (w3/159)", () => {
  describe("found id redirects with sub-path, query and hash kept", () => {
    it.each([
      [
        "web service",
        `/resource/${SRV}/logs?level=error#bottom`,
        `/services/${SRV}/logs?level=error#bottom`,
        {
          Server: () => ({
            server: { __typename: "Service", id: SRV, type: "web_service" },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "static site",
        `/resource/${SRV}/headers?a=1#h`,
        `/static/${SRV}/headers?a=1#h`,
        {
          Server: () => ({
            server: { __typename: "Service", id: SRV, type: "static_site" },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "cron job",
        `/resource/${CRN}/runs?limit=10`,
        `/services/${CRN}/runs?limit=10`,
        {
          Server: () => ({
            server: { __typename: "Service", id: CRN, type: "cron_job" },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "database",
        `/resource/${DPG}/recovery?step=1#pitr`,
        `/databases/${DPG}/recovery?step=1#pitr`,
        {
          Database: () => ({
            database: { __typename: "Database", id: DPG },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "Key Value instance",
        `/resource/${RED}/metrics?range=1h#cpu`,
        `/keyvalue/${RED}/metrics?range=1h#cpu`,
        {
          KeyValue: () => ({
            keyValue: { __typename: "KeyValue", id: RED },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "environment group",
        `/resource/${EVG}/anything?x=1#env`,
        `/env-groups/${EVG}?x=1#env`,
        {
          EnvGroup: () => ({
            envGroup: { __typename: "EnvGroup", id: EVG },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "sandbox group",
        `/resource/${SBG}/settings?a=1#limits`,
        `/sandbox-groups/${SBG}/settings?a=1#limits`,
        {
          SandboxGroup: () => ({
            sandboxGroup: { __typename: "SandboxGroup", id: SBG },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "sandbox (lands directly on its group's drawer)",
        `/resource/${SBX}/configurations?a=1#meta`,
        `/sandbox-groups/${SBG}?sandbox=${SBX}&tab=details&a=1#meta`,
        {
          ResourceTypeBySandboxId: () => ({
            sandbox: {
              __typename: "Sandbox",
              id: SBX,
              sandboxGroupId: SBG,
              workspace: "tea-mine",
            },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "sandbox snapshot (lands directly on its group's snapshot drawer)",
        `/resource/${SNP}?a=1#meta`,
        `/sandbox-groups/${SBG}/snapshots?snapshot=${SNP}&a=1#meta`,
        {
          ResourceTypeBySandboxSnapshotId: () => ({
            sandboxSnapshot: {
              __typename: "SandboxSnapshot",
              id: SNP,
              sandboxGroupId: SBG,
            },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "Blueprint (exs-)",
        `/resource/${EXS}/syncs?a=1#top`,
        `/blueprints/${EXS}/syncs?a=1#top`,
        {
          Blueprint: () => ({
            blueprint: { __typename: "Blueprint", id: EXS },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "Blueprint (legacy blp-)",
        `/resource/${BLP}/settings?a=1`,
        `/blueprints/${BLP}/settings?a=1`,
        {
          Blueprint: () => ({
            blueprint: { __typename: "Blueprint", id: EXS },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "webhook",
        `/resource/${WHK}/settings?a=1#events`,
        `/webhook/${WHK}/settings?a=1#events`,
        {
          WebhookEndpoint: () => ({
            webhookEndpoint: { __typename: "WebhookEndpoint", id: WHK },
          }),
        } satisfies ScriptHandlers,
      ],
      [
        "build source",
        `/resource/${BDS}/settings?a=1#x`,
        `/build-sources/${BDS}/settings?a=1#x`,
        {
          BuildSource: () => ({
            buildSource: { __typename: "BuildSource", id: BDS },
          }),
        } satisfies ScriptHandlers,
      ],
    ])("redirects a found %s", async (_label, from, expected, handlers) => {
      const { router } = await visitResource(from, handlers);
      expect(fullHref(router)).toBe(expected);
      expect(router.history.length).toBe(1);
    });

    it("keeps /resource/<id> as its URL while the lookup is in flight", async () => {
      const gate = heldLink();
      const script = scriptedClient(
        {
          Database: () => ({
            database: { __typename: "Database", id: DPG },
          }),
        },
        [gate.link],
      );
      const path = `/resource/${DPG}/logs?level=error#top`;
      const router = createResourceTestRouter(path, script);
      const loadPromise = router.load();

      // Wait a microtask so beforeLoad finishes and loader invokes Apollo.
      await new Promise((resolve) => setTimeout(resolve, 10));
      expect(router.state.location.pathname).toBe(`/resource/${DPG}/logs`);
      expect(router.state.status).toBe("pending");

      gate.release();
      await loadPromise;
      expect(fullHref(router)).toBe(`/databases/${DPG}/logs?level=error#top`);
      expect(router.history.length).toBe(1);
    });

    // w1/227: bex-api answers a group of the caller's other workspace as not
    // found to a read naming the selected one, and with its owner to a read
    // by id alone, which the group's page then selects.
    it("looks a sandbox group up by id alone, so one of another workspace lands", async () => {
      const { router, script } = await visitResource(`/resource/${SBG}`, {
        SandboxGroup: (variables) =>
          variables.ownerId
            ? refusal("SANDBOX_GROUP_NOT_FOUND")
            : {
                sandboxGroup: {
                  __typename: "SandboxGroup",
                  id: SBG,
                  ownerId: "tea-other",
                },
              },
      });
      expect(fullHref(router)).toBe(`/sandbox-groups/${SBG}`);
      expect(
        script.sent.find((op) => op.name === "SandboxGroup")?.variables,
      ).toEqual({ id: SBG });
    });

    // A snapshot of the caller's other workspace reads by id alone, as the
    // group lookup above does: naming the selected workspace answers
    // not-found, while bex-api answers with its group when read by id.
    it("looks a snapshot up by id alone, so one of another workspace lands", async () => {
      const { router, script } = await visitResource(`/resource/${SNP}`, {
        ResourceTypeBySandboxSnapshotId: (variables) =>
          variables.ownerId
            ? refusal("SNAPSHOT_NOT_FOUND")
            : {
                sandboxSnapshot: {
                  __typename: "SandboxSnapshot",
                  id: SNP,
                  sandboxGroupId: SBG,
                },
              },
      });
      expect(fullHref(router)).toBe(
        `/sandbox-groups/${SBG}/snapshots?snapshot=${SNP}`,
      );
      expect(
        script.sent.find((op) => op.name === "ResourceTypeBySandboxSnapshotId")
          ?.variables,
      ).toEqual({ id: SNP });
    });

    it("queries legacy blp- Blueprint ids with the canonical exs- prefix", async () => {
      const { script } = await visitResource(`/resource/${BLP}`, {
        Blueprint: () => ({
          blueprint: { __typename: "Blueprint", id: EXS },
        }),
      });
      expect(
        script.sent.find((op) => op.name === "Blueprint")?.variables,
      ).toEqual({ id: EXS });
    });
  });

  describe("dead id stays at /resource/<id> and draws Render's <Label> not found with Return home alone", () => {
    it.each([
      ["srv", SRV, "Server", "Service not found"],
      ["crn", CRN, "Server", "Cron job not found"],
      ["dpg", DPG, "Database", "Database not found"],
      ["red", RED, "KeyValue", "Key Value instance not found"],
      ["evg", EVG, "EnvGroup", "Environment group not found"],
      ["sbg", SBG, "SandboxGroup", "Sandbox group not found"],
      ["sbx", SBX, "ResourceTypeBySandboxId", "Sandbox not found"],
      [
        "snp",
        SNP,
        "ResourceTypeBySandboxSnapshotId",
        "Sandbox snapshot not found",
      ],
      ["exs", EXS, "Blueprint", "Blueprint not found"],
      ["blp", BLP, "Blueprint", "Blueprint not found"],
      ["whk", WHK, "WebhookEndpoint", "Webhook not found"],
      ["bds", BDS, "BuildSource", "Build source not found"],
    ])(
      "draws %s dead id (%s) as %s",
      async (_prefix, id, opName, expectedHeading) => {
        const path = `/resource/${id}/settings`;
        const { router } = await visitResource(path, {
          [opName]: () => refusal("NOT_FOUND"),
        });

        expect(
          await screen.findByRole("heading", { name: expectedHeading }),
        ).toBeInTheDocument();
        const state = stateRegion();
        expect(state.getByText(id)).toBeInTheDocument();
        expect(
          state
            .getAllByRole("link")
            .map((link) => [link.textContent, link.getAttribute("href")]),
        ).toEqual([["Return home", "/"]]);
        expect(router.state.location.pathname).toBe(path);
      },
    );

    it("also draws <Label> not found when the query returns an empty answer with no error", async () => {
      const path = `/resource/${DPG}`;
      const { router } = await visitResource(path, {
        Database: () => ({ database: null }),
      });

      expect(
        await screen.findByRole("heading", { name: "Database not found" }),
      ).toBeInTheDocument();
      expect(stateRegion().getByText(DPG)).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(path);
    });
  });

  describe("refused read (403) stays at /resource/<id> and draws Access denied", () => {
    it("draws bare Access denied without a join hint", async () => {
      const path = `/resource/${DPG}/logs`;
      const { router } = await visitResource(path, {
        Database: () => refusal("FORBIDDEN"),
      });

      expect(
        await screen.findByRole("heading", { name: "Access denied" }),
      ).toBeInTheDocument();
      expect(stateRegion().getByText(DPG)).toBeInTheDocument();
      expect(
        stateRegion().getByRole("link", { name: "Return home" }),
      ).toHaveAttribute("href", "/");
      expect(router.state.location.pathname).toBe(path);
    });

    it("draws Access denied for a refused build source", async () => {
      const path = `/resource/${BDS}`;
      const { router } = await visitResource(path, {
        BuildSource: () => refusal("FORBIDDEN"),
      });
      expect(
        await screen.findByRole("heading", { name: "Access denied" }),
      ).toBeInTheDocument();
      expect(stateRegion().getByText(BDS)).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(path);
    });

    it("forwards extensions.joinHint.workspaceId to Access denied (w3/158)", async () => {
      const path = `/resource/${SRV}`;
      const { router } = await visitResource(path, {
        Server: () =>
          refusal("FORBIDDEN", { joinHint: { workspaceId: "tea-web" } }),
        Organizations: () => ({ organizations: [organization("MEMBER")] }),
      });

      expect(
        await screen.findByRole("button", { name: "Join workspace" }),
      ).toBeInTheDocument();
      expect(
        screen
          .getByRole("heading", { name: "Access denied" })
          .closest("[data-resource-state]"),
      ).toHaveTextContent(
        "It belongs to acme-web, a workspace in Acme that you can join.",
      );
      expect(router.state.location.pathname).toBe(path);
    });
  });

  describe("other errors, expired sessions, unknown prefixes and short ids", () => {
    it("redirects home on any non-403/non-404 error", async () => {
      const { router } = await visitResource(`/resource/${DPG}/logs`, {
        Database: () => {
          throw new Error("internal server error");
        },
      });
      expect(fullHref(router)).toBe("/");
      expect(router.history.length).toBe(1);
    });

    it("keeps its URL and draws Sign in when the session expired (401)", async () => {
      const path = `/resource/${SRV}`;
      const { router } = await visitResource(path, {
        Server: () => {
          throw new ServerError("Unauthorized", {
            response: new Response(null, { status: 401 }),
            bodyText: "",
          });
        },
      });
      expect(
        await screen.findByRole("button", { name: "Sign in" }),
      ).toBeInTheDocument();
      expect(router.state.location.pathname).toBe(path);
    });

    it.each([
      `/resource/${idOf("prj")}`,
      `/resource/${idOf("dep")}`,
      `/resource/${idOf("SRV")}`,
      "/resource/srv-short",
      "/resource/nonsense",
    ])("redirects %s home without querying GraphQL", async (from) => {
      const { router, script } = await visitResource(from);
      expect(fullHref(router)).toBe("/");
      expect(router.history.length).toBe(1);
      expect(script.sent).toEqual([]);
    });

    it("answers a workflow id with notFound without querying GraphQL", async () => {
      const path = `/resource/${idOf("wfl")}`;
      const { router, script } = await visitResource(path);
      expect(router.state.matches.at(-1)?.status).toBe("notFound");
      expect(router.state.location.pathname).toBe(path);
      expect(script.sent).toEqual([]);
    });
  });
});

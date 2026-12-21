import { createFileRoute, notFound, redirect } from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  loadRouteResource,
  RESOURCE_STATE_TITLE_OPTIONS,
  stateTitle,
  titleHead,
  type RouteResource,
} from "@/common/lib/document-head";
import {
  redirectPreservingSuffix,
  resourceRedirectTarget,
  sandboxGroupAliasPath,
  splatParts,
  type ResourceRedirectPrefix,
  type ResourceRedirectTarget,
} from "@/common/lib/render-alias";
import {
  ResourceNotFound,
  ResourceStatePage,
  ResourceStateView,
  type MissingResourceKind,
} from "@/common/components/resource-not-found";
import { missingResourceNotFoundTitleKey } from "@/common/lib/resource-read-state";
import type { RouterContext } from "@/common/types/router-context";
import { canonicalBlueprintLinkId } from "@/features/blueprints/lib/link-id";
import { serviceBaseForType } from "@/features/services/lib/service-base";
import {
  BlueprintDocument,
  BuildSourceDocument,
  DatabaseDocument,
  EnvGroupDocument,
  KeyValueDocument,
  SandboxGroupDocument,
  ServerDocument,
  WebhookEndpointDocument,
} from "@/graphql/definitions";

/** Render's prefix → `ResourceNotFound` label table (`ResourceRedirector`, w3/159). */
const RESOURCE_PREFIX_KIND: Record<
  ResourceRedirectPrefix,
  MissingResourceKind
> = {
  srv: "service",
  crn: "cronJob",
  dpg: "database",
  red: "keyValue",
  evg: "envGroup",
  sbg: "sandboxGroup",
  sbx: "sandbox",
  snp: "sandboxSnapshot",
  bds: "buildSource",
  exs: "blueprint",
  blp: "blueprint",
  whk: "webhook",
};

type ResourceRedirectLoaderData =
  | { state: "not-found"; id: string; kind: MissingResourceKind }
  | {
      state: "forbidden";
      id: string;
      kind: MissingResourceKind;
      joinHintWorkspaceId?: string;
    }
  | { state: "unauthenticated"; id: string; kind: MissingResourceKind };

type LookupTarget = Extract<ResourceRedirectTarget, { outcome: "lookup" }>;

/**
 * Look up a known-prefix resource by id (mirroring Render's `ResourceRedirector`
 * `resourceTypeBy…Id` queries, w3/159) and return its canonical landing path
 * when found, or the classified failure state otherwise.
 */
async function resolveResourceDestination(
  client: RouterContext["client"],
  target: LookupTarget,
): Promise<RouteResource<string>> {
  const { id, prefix, rest, path } = target;
  const sub = rest.join("/");
  switch (prefix) {
    case "srv":
    case "crn":
      return loadRouteResource(
        () =>
          client.query({
            query: ServerDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => {
          const server = data?.server;
          if (!server) return null;
          const base = serviceBaseForType(server.type ?? "");
          return sub ? `${base}/${id}/${sub}` : `${base}/${id}`;
        },
      );
    case "dpg":
      return loadRouteResource(
        () =>
          client.query({
            query: DatabaseDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.database ? path : null),
      );
    case "red":
      return loadRouteResource(
        () =>
          client.query({
            query: KeyValueDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.keyValue ? path : null),
      );
    case "evg":
      return loadRouteResource(
        () =>
          client.query({
            query: EnvGroupDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.envGroup ? path : null),
      );
    case "sbg":
      return loadRouteResource(
        () =>
          client.query({
            query: SandboxGroupDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.sandboxGroup ? path : null),
      );
    case "sbx":
      return loadRouteResource(
        () =>
          import("@/graphql/documents/ResourceTypeBySandboxIdDocument").then(
            ({ ResourceTypeBySandboxIdDocument }) =>
              client.query({
                query: ResourceTypeBySandboxIdDocument,
                variables: { id },
                fetchPolicy: "no-cache",
                errorPolicy: "all",
              }),
          ),
        (data) => {
          const sandbox = data?.sandbox;
          if (!sandbox) return null;
          return sandbox.sandboxGroupId
            ? (sandboxGroupAliasPath([
                sandbox.sandboxGroupId,
                "sandboxes",
                id,
                ...rest,
              ]) ?? path)
            : path;
        },
      );
    case "snp":
      return loadRouteResource(
        () =>
          import("@/graphql/documents/ResourceTypeBySandboxSnapshotIdDocument").then(
            ({ ResourceTypeBySandboxSnapshotIdDocument }) =>
              client.query({
                query: ResourceTypeBySandboxSnapshotIdDocument,
                variables: { id },
                fetchPolicy: "no-cache",
                errorPolicy: "all",
              }),
          ),
        (data) => {
          const snapshot = data?.sandboxSnapshot;
          if (!snapshot) return null;
          return snapshot.sandboxGroupId
            ? (sandboxGroupAliasPath([
                snapshot.sandboxGroupId,
                "snapshots",
                id,
              ]) ?? path)
            : path;
        },
      );
    case "bds":
      return loadRouteResource(
        () =>
          client.query({
            query: BuildSourceDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.buildSource ? path : null),
      );
    case "exs":
    case "blp":
      return loadRouteResource(
        () =>
          client.query({
            query: BlueprintDocument,
            variables: { id: canonicalBlueprintLinkId(id) },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.blueprint ? path : null),
      );
    case "whk":
      return loadRouteResource(
        () =>
          client.query({
            query: WebhookEndpointDocument,
            variables: { id },
            fetchPolicy: "no-cache",
            errorPolicy: "all",
          }),
        (data) => (data?.webhookEndpoint ? path : null),
      );
  }
}

/**
 * Render's `/resource/<id>[/…]` (w3/m705, w3/159; its `ResourceRedirector`):
 * resolves a known-prefix id before redirecting (sub-path, query and hash
 * kept). A dead id keeps `/resource/<id>` and draws "`<Label>` not found" with
 * Render's prefix label table and Return home alone; a 403 draws Access denied
 * (with join hint); any other error, an unknown prefix, and a short/malformed
 * id redirect home.
 */
export const Route = createFileRoute("/resource/$")({
  staticData: { chrome: true },
  beforeLoad: (args) => {
    requireAuth()(args);
    const target = resourceRedirectTarget(splatParts(args.params._splat));
    if (target.outcome === "not-found") throw notFound();
    if (target.outcome === "home") {
      throw redirect({ to: "/", replace: true });
    }
  },
  loader: async ({
    context,
    params,
    location,
  }): Promise<ResourceRedirectLoaderData> => {
    const target = resourceRedirectTarget(splatParts(params._splat));
    if (target.outcome !== "lookup") {
      throw redirect({ to: "/", replace: true });
    }
    const result = await resolveResourceDestination(context.client, target);
    if (result.state === "ready") {
      redirectPreservingSuffix(result.resource, location);
    }
    if (result.state === "error") {
      throw redirect({ to: "/", replace: true });
    }
    const kind = RESOURCE_PREFIX_KIND[target.prefix];
    if (result.state === "forbidden") {
      return {
        state: "forbidden",
        id: target.id,
        kind,
        joinHintWorkspaceId: result.joinHintWorkspaceId,
      };
    }
    return { state: result.state, id: target.id, kind };
  },
  head: ({ loaderData, match }) =>
    titleHead(
      stateTitle(loaderData, {
        ...RESOURCE_STATE_TITLE_OPTIONS,
        notFoundKey: loaderData
          ? missingResourceNotFoundTitleKey(loaderData.kind)
          : undefined,
      }),
      match,
    ),
  component: ResourceRedirectPage,
});

function ResourceRedirectPage() {
  const outcome = Route.useLoaderData();
  return (
    <ResourceStatePage>
      <ResourceStateView
        state={outcome.state}
        id={outcome.id}
        joinHintWorkspaceId={
          outcome.state === "forbidden"
            ? outcome.joinHintWorkspaceId
            : undefined
        }
        notFound={
          <ResourceNotFound kind={outcome.kind} id={outcome.id} links={[]} />
        }
      />
    </ResourceStatePage>
  );
}

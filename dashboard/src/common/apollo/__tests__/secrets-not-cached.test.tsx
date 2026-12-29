import type { ReactNode } from "react";
import { act, renderHook, waitFor } from "@testing-library/react";
import { renderToString } from "react-dom/server";
import type { ApolloClient } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { describe, expect, it, vi } from "vitest";
import type { Session } from "@ory/client-fetch";
import { fakeBexApi, settle, type Answers } from "@/test/fake-bex-api";
import { mockCapabilities } from "@/test/mocks/capabilities";
import { fetchConnectionInfo as fetchDatabaseInfo } from "@/features/databases/hooks/use-connection-info";
import {
  useRecovery,
  type ExportItem,
} from "@/features/databases/hooks/use-recovery";
import { fetchConnectionInfo as fetchKeyValueInfo } from "@/features/keyvalue/hooks/use-connection-info";
import { readDatastoreUrl } from "@/features/services/hooks/use-datastore-url";
import { useRevealEnvVar } from "@/features/services/hooks/use-env-vars";
import { useRevealSecretFile } from "@/features/services/hooks/use-secret-files";
import { useDeployHook } from "@/features/services/hooks/use-deploy-hook";
import {
  useRevealBuildSourceEnvVar,
  useRevealBuildSourceSecretFile,
} from "@/features/build-sources/hooks/use-build-source-env";
import {
  useRevealEnvGroupSecretFile,
  useRevealEnvGroupVar,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import { useCreateApiKey } from "@/features/api-keys/hooks/use-create-api-key";
import { useCreateWebhook } from "@/features/webhooks/hooks/use-create-webhook";
import { useWebhookSigningSecret } from "@/features/webhooks/hooks/use-webhook-signing-secret";
import { useWebhook } from "@/features/webhooks/hooks/use-webhook";
import { useWorkspaceCreationBilling } from "@/features/workspaces/hooks/use-workspace-creation-billing";
import { Route as WebhookRoute } from "@/routes/webhook.$webhookId";

// A secret lives only in the component that shows it.

vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => ({ currentWorkspaceId: "tea-1" }),
}));
vi.mock("@/features/capabilities/hooks/use-capabilities", () => ({
  useCapabilities: () => mockCapabilities(),
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));
const openDownloadURL = vi.hoisted(() => vi.fn());
vi.mock("@/common/lib/download-file", () => ({ openDownloadURL }));

const SECRET = "s3cret-value";
const ROTATED = "s3cret-rotated";

function setup(answers: Parameters<typeof fakeBexApi>[0]) {
  const api = fakeBexApi(answers);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <ApolloProvider client={api.client}>{children}</ApolloProvider>
  );
  return { ...api, wrapper };
}

const cached = (client: ApolloClient) => JSON.stringify(client.cache.extract());

describe("a secret is never written to the Apollo cache", () => {
  const reads: Array<{
    operation: string;
    answers: Answers;
    /** A hook that returns the read, or the read itself. */
    useRead: (client: ApolloClient) => () => Promise<unknown>;
  }> = [
    {
      operation: "DatabaseConnectionInfo",
      answers: {
        databaseConnectionInfo: { __typename: "PostgresConnectionInfo" },
        "databaseConnectionInfo.password": SECRET,
        "databaseConnectionInfo.internalConnectionString": SECRET,
      },
      useRead: (client) => () => fetchDatabaseInfo(client, "dpg-1"),
    },
    {
      operation: "KeyValueConnectionInfo",
      answers: {
        keyValueConnectionInfo: { __typename: "KeyValueConnectionInfo" },
        "keyValueConnectionInfo.internalConnectionString": SECRET,
      },
      useRead: (client) => () => fetchKeyValueInfo(client, "red-1"),
    },
    {
      operation: "DatabaseConnectionInfo",
      answers: {
        databaseConnectionInfo: { __typename: "PostgresConnectionInfo" },
        "databaseConnectionInfo.internalConnectionString": SECRET,
      },
      useRead: (client) => () =>
        readDatastoreUrl(client, {
          kind: "postgres",
          sourceId: "dpg-1",
          internal: true,
        } as Parameters<typeof readDatastoreUrl>[1]),
    },
    {
      operation: "KeyValueConnectionInfo",
      answers: {
        keyValueConnectionInfo: { __typename: "KeyValueConnectionInfo" },
        "keyValueConnectionInfo.internalConnectionString": SECRET,
      },
      useRead: (client) => () =>
        readDatastoreUrl(client, {
          kind: "keyvalue",
          sourceId: "red-1",
          internal: true,
        } as Parameters<typeof readDatastoreUrl>[1]),
    },
    {
      operation: "EnvVarValue",
      answers: {
        service: { __typename: "Service", id: "srv-1" },
        "service.envVar": { __typename: "EnvVar", key: "K", value: SECRET },
      },
      useRead: function useRead() {
        const reveal = useRevealEnvVar("srv-1");
        return () => reveal("K");
      },
    },
    {
      operation: "SecretFileContent",
      answers: {
        service: { __typename: "Service", id: "srv-1" },
        "service.secretFile": {
          __typename: "SecretFile",
          name: "f",
          content: SECRET,
        },
      },
      useRead: function useRead() {
        const reveal = useRevealSecretFile("srv-1");
        return () => reveal("f");
      },
    },
    {
      operation: "BuildSourceEnvVarValue",
      answers: {
        buildSource: { __typename: "BuildSource", id: "bsr-1" },
        "buildSource.envVar": { __typename: "EnvVar", key: "K", value: SECRET },
      },
      useRead: function useRead() {
        const reveal = useRevealBuildSourceEnvVar("bsr-1");
        return () => reveal("K");
      },
    },
    {
      operation: "BuildSourceSecretFileContent",
      answers: {
        buildSource: { __typename: "BuildSource", id: "bsr-1" },
        "buildSource.secretFile": {
          __typename: "SecretFile",
          name: "f",
          content: SECRET,
        },
      },
      useRead: function useRead() {
        const reveal = useRevealBuildSourceSecretFile("bsr-1");
        return () => reveal("f");
      },
    },
    {
      operation: "EnvGroupVarValue",
      answers: {
        envGroupVar: { __typename: "EnvGroupVar", key: "K", value: SECRET },
      },
      useRead: function useRead() {
        const reveal = useRevealEnvGroupVar("evg-1");
        return () => reveal("K");
      },
    },
    {
      operation: "EnvGroupSecretFileContent",
      answers: {
        envGroupSecretFile: {
          __typename: "EnvGroupSecretFile",
          name: "f",
          content: SECRET,
        },
      },
      useRead: function useRead() {
        const reveal = useRevealEnvGroupSecretFile("evg-1");
        return () => reveal("f");
      },
    },
    {
      operation: "CreateApiKey",
      answers: {
        createApiKey: { __typename: "ApiKey", id: "key-1", secret: SECRET },
      },
      useRead: function useRead() {
        const { create } = useCreateApiKey("tea-1");
        return () => create("ci");
      },
    },
    {
      operation: "CreateWebhookEndpoint",
      answers: {
        createWebhookEndpoint: {
          __typename: "WebhookEndpoint",
          id: "whk-1",
          secret: SECRET,
        },
      },
      useRead: function useRead() {
        const { create } = useCreateWebhook();
        return () => create("hook", "https://example.com", [], true);
      },
    },
  ];

  it.each(reads)("$operation", async ({ operation, answers, useRead }) => {
    const { client, names, wrapper } = setup({ [operation]: answers });
    const { result } = renderHook(() => useRead(client), { wrapper });
    let value: unknown;
    await act(async () => {
      value = await result.current();
    });
    expect(names()).toEqual([operation]);
    expect(JSON.stringify(value)).toContain(SECRET);
    expect(cached(client)).not.toContain(SECRET);
  });

  it("DeployHook, and the URL that replaces it", async () => {
    const { client, names, wrapper } = setup({
      DeployHook: { deployHook: { __typename: "DeployHook", url: SECRET } },
      RegenerateDeployHook: {
        regenerateDeployHook: { __typename: "DeployHook", url: ROTATED },
      },
    });
    const { result } = renderHook(() => useDeployHook("srv-1"), { wrapper });
    await waitFor(() => expect(result.current.url).toBe(SECRET));
    await act(async () => {
      expect(await result.current.regenerate()).toBe(true);
    });
    await settle();
    expect(result.current.url).toBe(ROTATED);
    expect(names()).toEqual(["DeployHook", "RegenerateDeployHook"]);
    expect(cached(client)).not.toContain(SECRET);
    expect(cached(client)).not.toContain(ROTATED);
  });

  it("WebhookSigningSecret", async () => {
    const { client, wrapper } = setup({
      WebhookSigningSecret: {
        webhookEndpoint: { __typename: "WebhookEndpoint", id: "whk-1" },
        "webhookEndpoint.secret": SECRET,
      },
    });
    const { result } = renderHook(() => useWebhookSigningSecret("whk-1"), {
      wrapper,
    });
    await waitFor(() => expect(result.current.secret).toBe(SECRET));
    expect(cached(client)).not.toContain(SECRET);
  });

  it("DatabaseExportLinks", async () => {
    const { client, names, wrapper } = setup({
      DatabaseRecoveryInfo: {},
      DatabaseExportLinks: {
        databaseExports: [
          { __typename: "DatabaseExport", id: "exp-1", url: SECRET },
          { __typename: "DatabaseExport", id: "exp-2", url: ROTATED },
        ],
      },
    });
    const { result } = renderHook(() => useRecovery("dpg-1"), { wrapper });
    await act(() =>
      result.current.downloadExport({
        id: "exp-1",
        filename: "dump.dir.tar.gz",
      } as ExportItem),
    );
    expect(names()).toContain("DatabaseExportLinks");
    expect(openDownloadURL).toHaveBeenCalledWith(SECRET, "dump.dir.tar.gz");
    expect(cached(client)).not.toContain(SECRET);
    expect(cached(client)).not.toContain(ROTATED);
  });

  const attempt = {
    __typename: "WorkspaceCreationAttempt",
    id: "wca-1",
    plan: "pro",
    state: "setup_pending",
    clientSecret: SECRET,
  };

  it("WorkspaceCreationAttempt", async () => {
    const { client, names, wrapper } = setup({
      WorkspaceCreationPolicy: {},
      WorkspaceCreationAttempt: { workspaceCreationAttempt: attempt },
    });
    const { result } = renderHook(
      () => useWorkspaceCreationBilling("pro", "wca-1"),
      { wrapper },
    );
    await waitFor(() =>
      expect(result.current.attempt?.clientSecret).toBe(SECRET),
    );
    await settle();
    expect(names().toSorted()).toEqual([
      "WorkspaceCreationAttempt",
      "WorkspaceCreationPolicy",
    ]);
    expect(cached(client)).not.toContain(SECRET);
  });

  it("PrepareWorkspaceCreation", async () => {
    const { client, wrapper } = setup({
      WorkspaceCreationPolicy: {},
      PrepareWorkspaceCreation: { prepareWorkspaceCreation: attempt },
    });
    const { result } = renderHook(() => useWorkspaceCreationBilling("pro"), {
      wrapper,
    });
    await act(async () => {
      await result.current.prepare("acme", "billing@example.com", true);
    });
    expect(result.current.attempt?.clientSecret).toBe(SECRET);
    expect(cached(client)).not.toContain(SECRET);
  });
});

describe("the webhook page's server render", () => {
  const endpoint: Answers = {
    webhookEndpoint: {
      __typename: "WebhookEndpoint",
      id: "whk-1",
      name: "hook",
    },
    "webhookEndpoint.secret": SECRET,
  };

  it("loads the endpoint without its secret, and reads no secret", async () => {
    const {
      client,
      asked,
      names,
      wrapper: Wrapper,
    } = setup({
      WebhookEndpoint: endpoint,
      WebhookSigningSecret: endpoint,
    });
    const { loader } = WebhookRoute.options as unknown as {
      loader: (args: object) => Promise<unknown>;
    };
    const loaded = await loader({
      context: { client, workspaceId: "tea-1", session: {} as Session },
      params: { webhookId: "whk-1" },
      cause: "enter",
    });

    function Page() {
      const { endpoint } = useWebhook("whk-1");
      const { secret } = useWebhookSigningSecret("whk-1");
      return (
        <p>
          {endpoint?.name}|{secret}|
        </p>
      );
    }
    const html = renderToString(
      <Wrapper>
        <Page />
      </Wrapper>,
    );
    await settle();

    expect(html).toContain("hook");
    expect(names()).toEqual(["WebhookEndpoint"]);
    expect(asked[0]?.variables).toEqual({ id: "whk-1" });
    for (const sent of [html, JSON.stringify(loaded), cached(client)]) {
      expect(sent).not.toContain(SECRET);
    }
  });
});

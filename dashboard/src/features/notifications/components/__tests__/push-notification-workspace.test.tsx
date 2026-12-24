import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import {
  PushNotificationEvent,
  type PushNotificationSettingsInput,
} from "@/graphql/definitions";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { apolloDefaultOptions } from "@/common/apollo/default-options";
import { PushNotificationSettingsPanel } from "@/features/notifications/components/push-notification-settings-panel";
import {
  clonePushSettings,
  defaultPushNotificationSettings,
} from "@/features/notifications/hooks/use-push-notification-settings";
import { Route } from "@/routes/notifications";
import { respond, settle } from "@/test/fake-bex-api";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useBlocker: () => ({ status: "idle" }),
}));
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const selected = vi.hoisted(() => ({
  currentWorkspaceId: null as string | null,
}));
vi.mock("@/features/workspaces/context/hooks", () => ({
  useWorkspace: () => selected,
}));

const DEFAULT = "tea-default";
const OTHER = "tea-other";
const { DeployFailed, ServerFailed, CronFailed } = PushNotificationEvent;

/** bex-api's policies by workspace. No ownerId is the default workspace's. */
let policies: Record<string, PushNotificationSettingsInput>;
let asked: { name: string; ownerId: unknown }[];
/** Holds a save's answer until it is called, when set. */
let release: (() => void) | null;
let holdSaves: boolean;

function client() {
  const link = new ApolloLink(
    (op) =>
      new Observable((sub) => {
        const name = op.operationName ?? "";
        const { ownerId, settings } = op.variables;
        const workspace = (ownerId as string | null | undefined) ?? DEFAULT;
        asked.push({ name, ownerId });
        const saving = name === "UpdatePushNotificationSettings";
        if (saving) {
          policies[workspace] = settings as PushNotificationSettingsInput;
        }
        const policy = {
          __typename: "PushNotificationSettings",
          ...clonePushSettings(policies[workspace]),
        };
        const answer = () => {
          sub.next({
            data: respond(op.query, {
              pushNotificationsAvailable: true,
              webPushAvailable: true,
              pushEventUrgencies: [],
              pushNotificationSettings: policy,
              updatePushNotificationSettings: policy,
              services: [],
            }) as Record<string, unknown>,
          });
          sub.complete();
        };
        if (saving && holdSaves) release = answer;
        else answer();
      }),
  );
  return new ApolloClient({
    link,
    cache: new InMemoryCache(apolloCacheConfig),
    defaultOptions: apolloDefaultOptions,
  });
}

function show(apollo = client()) {
  const page = () => (
    <ApolloProvider client={apollo}>
      <PushNotificationSettingsPanel />
    </ApolloProvider>
  );
  const { rerender } = render(page());
  return {
    async select(workspace: string) {
      selected.currentWorkspaceId = workspace;
      rerender(page());
      await settle();
    },
  };
}

const filter = (name: string) =>
  within(screen.getByRole("group", { name: "Event filters" })).getByRole(
    "checkbox",
    { name: new RegExp(name) },
  );
const save = () => screen.getByRole("button", { name: "Save push settings" });
const events = (workspace: string) => [...policies[workspace].events].sort();

beforeEach(() => {
  selected.currentWorkspaceId = OTHER;
  policies = {
    [DEFAULT]: clonePushSettings(defaultPushNotificationSettings),
    [OTHER]: {
      ...clonePushSettings(defaultPushNotificationSettings),
      events: [DeployFailed, ServerFailed],
    },
  };
  asked = [];
  release = null;
  holdSaves = false;
});

describe("the push policy of the selected workspace", () => {
  it("is what the panel shows and saves, and the default workspace's stays as it was", async () => {
    const user = userEvent.setup();
    const { select } = show();
    await settle();
    expect(filter("Deploy failed")).toBeChecked();
    expect(filter("Cron run failed")).not.toBeChecked();

    await user.click(filter("Deploy failed"));
    await user.click(save());
    await settle();

    expect(events(OTHER)).toEqual([ServerFailed]);
    expect(events(DEFAULT)).toEqual(
      [DeployFailed, ServerFailed, CronFailed].sort(),
    );
    expect(filter("Deploy failed")).not.toBeChecked();

    await select(DEFAULT);
    expect(filter("Deploy failed")).toBeChecked();
    expect(filter("Cron run failed")).toBeChecked();
  });

  it("does not carry unsaved edits to a workspace with the same policy", async () => {
    policies[OTHER] = clonePushSettings(policies[DEFAULT]);
    const user = userEvent.setup();
    const { select } = show();
    await settle();
    // Both answers are cached, so no loading state separates the two forms.
    await select(DEFAULT);
    await select(OTHER);
    await user.click(filter("Deploy failed"));
    expect(save()).toBeEnabled();

    await select(DEFAULT);
    expect(filter("Deploy failed")).toBeChecked();
    expect(save()).toBeDisabled();
  });

  it("files a save that lands after a switch under the workspace it was for", async () => {
    holdSaves = true;
    const user = userEvent.setup();
    const { select } = show();
    await settle();
    await user.click(filter("Deploy failed"));
    await user.click(save());
    await select(DEFAULT);
    release!();
    await settle();

    expect(filter("Deploy failed")).toBeChecked();
    expect(events(OTHER)).toEqual([ServerFailed]);
  });

  it("is not read, or shown, before a workspace is selected", async () => {
    selected.currentWorkspaceId = null;
    show();
    await settle();
    expect(asked).toEqual([]);
    expect(screen.queryByRole("group", { name: "Event filters" })).toBeNull();
  });

  it("is what the route's loader reads, so the panel mounts from it", async () => {
    const apollo = client();
    const loader = Route.options.loader as unknown as (
      args: object,
    ) => Promise<unknown>;
    await loader({
      context: { client: apollo, workspaceId: OTHER },
      cause: "enter",
    });
    const reads = () =>
      asked.filter(({ name }) => name === "PushNotificationSettings");
    expect(reads()).toEqual([
      { name: "PushNotificationSettings", ownerId: OTHER },
    ]);
    show(apollo);
    await settle();
    expect(reads()).toHaveLength(1);
    expect(filter("Cron run failed")).not.toBeChecked();
  });
});

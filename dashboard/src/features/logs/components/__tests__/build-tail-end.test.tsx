import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render } from "@testing-library/react";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { FakeEventSource } from "@/test/mocks/event-source";
import { DeployDetailPage } from "@/features/deploys/components/deploy-detail-page";
import { BuildDetailPage } from "@/features/build-sources/components/build-detail-page";
import { BuildSourceDetailContext } from "@/features/build-sources/components/build-source-detail-context";
import type { BuildSourceView } from "@/features/build-sources/types";

// The two pages that follow a build, over their real reads and the real tail
// hook, as the build's tail ends (w3-routine/314). Only the stream and the
// server are fakes: a build is over for the page once its next poll says so.
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
}));
vi.mock("@/features/workspaces/context/hooks", async () =>
  (await import("@/test/mocks/workspace")).mockWorkspaceContext(),
);

const STARTED = "2026-12-29T15:36:00Z";
let building: boolean;
let streams: FakeEventSource[];
const last = () => streams[streams.length - 1];

const answers: Record<string, () => unknown> = {
  Deploy: () => ({
    deploy: {
      __typename: "Deploy",
      id: "dep-1",
      status: building ? "build_in_progress" : "update_in_progress",
      trigger: "api",
      image: "",
      imageSha: "",
      rollbackOf: "",
      buildAvailable: null,
      runtimeChanged: null,
      settingsAvailable: null,
      buildId: "",
      commitId: "",
      commitMessage: "",
      commitCreatedAt: null,
      createdAt: STARTED,
      updatedAt: STARTED,
      startedAt: STARTED,
      finishedAt: null,
      preDeployStatus: "",
      initialDeployHookStatus: "",
      initialDeployHookFinishedAt: null,
      failureReason: "",
      cancelReason: "",
      stallReason: "",
      clearCache: false,
      isTransitionToFreeTier: false,
      blueprintId: null,
      blueprintSyncId: null,
      timedOutSeconds: null,
      reservedPort: null,
      triggerDetails: null,
      canceledBy: null,
      canceledWithApiKey: false,
      failureReasonTemplate: null,
      stallReasonTemplate: null,
      cancelReasonTemplate: null,
    },
  }),
  BuildSourceBuild: () => ({
    build: {
      __typename: "Build",
      id: "bld-1",
      buildSourceId: "bds-1",
      cursor: "bld-1",
      createdAt: STARTED,
      updatedAt: STARTED,
      buildRun: {
        __typename: "BuildRun",
        id: "bld-1",
        status: building ? "build_in_progress" : "succeeded",
        buildStartedAt: STARTED,
        buildFinishedAt: building ? null : "2026-12-29T15:40:00Z",
        runtime: null,
        commitId: null,
        commitUrl: null,
      },
      image: null,
      deploys: [],
      skippedServices: [],
    },
  }),
};
// Every other read stays unanswered: neither page waits for one to follow.
const server = new ApolloLink(
  ({ operationName }) =>
    new Observable((sub) => {
      const answer = answers[operationName ?? ""];
      if (!answer) return;
      sub.next({ data: answer() as Record<string, unknown> });
      sub.complete();
    }),
);

const SOURCE = {
  id: "bds-1",
  name: "shared-api",
  kind: "git",
  git: { repoUrl: "https://github.com/acme/shared-api", branch: "main" },
  serviceLinks: [],
} as unknown as BuildSourceView;

const pages = [
  {
    page: "deploy",
    pollMs: 3000,
    view: <DeployDetailPage serviceId="srv-1" deployId="dep-1" />,
  },
  {
    page: "Build Source build",
    pollMs: 5000,
    view: (
      <BuildSourceDetailContext.Provider
        value={{
          buildSource: SOURCE,
          refetch: async () => SOURCE,
          buildLatestCommit: async () => undefined,
          buildingLatestCommit: false,
        }}
      >
        <BuildDetailPage buildSourceId="bds-1" buildId="bld-1" />
      </BuildSourceDetailContext.Provider>
    ),
  },
];

const banner = () =>
  document.body.textContent?.includes(
    "Live tail disconnected — reconnecting…",
  ) ?? false;
/** Whether the banner was drawn at any moment, however short. */
let seen: boolean;
let observer: MutationObserver;
const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

describe.each(pages)("the $page page's build tail", ({ pollMs, view }) => {
  beforeEach(async () => {
    vi.useFakeTimers();
    vi.setSystemTime(Date.parse("2026-12-29T15:36:30Z"));
    building = true;
    streams = [];
    vi.stubGlobal(
      "EventSource",
      class extends FakeEventSource {
        constructor(url: string) {
          super(url);
          streams.push(this);
        }
      },
    );
    seen = false;
    observer = new MutationObserver(() => {
      seen ||= banner();
    });
    observer.observe(document.body, {
      subtree: true,
      childList: true,
      characterData: true,
    });

    const client = new ApolloClient({
      link: server,
      cache: new InMemoryCache(apolloCacheConfig),
    });
    render(<ApolloProvider client={client}>{view}</ApolloProvider>);
    await wait(100);
    expect(streams).toHaveLength(1);
    act(() => last().open());
    await wait(4 * 60_000);
  });
  afterEach(() => {
    observer.disconnect();
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("ends with its build without a word", async () => {
    // Just after a poll, so the next one is as far away as it gets, and past
    // the browser's own reconnect, which finds no running build.
    act(() => last().drop());
    building = false;
    await wait(pollMs - 200);
    act(() => last().open());
    act(() => last().terminate("no running build is available to follow"));
    await wait(60_000);

    expect(seen).toBe(false);
    expect(last().closed).toBe(true);
    expect(streams).toHaveLength(1);
  });

  it("is disconnected as soon as it cannot be opened again", async () => {
    act(() => last().drop());
    await wait(2900);
    act(() => last().drop());
    expect(banner()).toBe(true);
    await wait(60_000);
    expect(banner()).toBe(true);
  });

  it("is disconnected when the build goes on and nothing answers", async () => {
    act(() => last().drop());
    await wait(9900);
    expect(seen).toBe(false);
    await wait(200);
    expect(banner()).toBe(true);
    act(() => last().open());
    expect(banner()).toBe(false);
  });
});

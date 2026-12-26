import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { ApolloClient, ApolloLink, InMemoryCache } from "@apollo/client";
import { ApolloProvider, useMutation } from "@apollo/client/react";
import { Observable } from "rxjs";
import { apolloCacheConfig } from "@/common/apollo/cache";
import { CancelDeployDocument, type DeployQuery } from "@/graphql/definitions";
import { DeployDetailPage } from "../deploy-detail-page";

// w1/m762 t005: the person who cancels a deploy from its open page reads
// "Canceled by you" there at once, as after a reload. The page stops reading
// a deploy once its status is terminal, so the canceler has to arrive on the
// cancel mutation's own answer. Real page, useDeploy and Notices over a real
// Apollo client; DeployActions is a button that sends the real CancelDeploy
// document, so the test fails when that document stops selecting the canceler.

const VIEWER = "me@example.com";

vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  Link: (await import("@/test/mocks/router-link")).PlainLink,
  // The root route's session, read by useViewerEmail.
  useRouteContext: () => ({
    session: { identity: { traits: { email: VIEWER } } },
  }),
}));

vi.mock("../deploy-log-panel", () => ({ DeployLogPanel: () => null }));
vi.mock("../deploy-actions", () => ({
  DeployActions: function CancelButton({
    serviceId,
    deployId,
  }: {
    serviceId: string;
    deployId: string;
  }) {
    const [cancel] = useMutation(CancelDeployDocument);
    return (
      <button
        type="button"
        onClick={() => void cancel({ variables: { serviceId, deployId } })}
      >
        Cancel
      </button>
    );
  },
}));

const SERVICE = "srv-db623dkkcuvc73d6ncu0";
const DEPLOY = "dep-db623dkkcuvc73d6ncug";
const STARTED_AT = "2026-12-04T15:31:43Z";
const CANCELED_AT = "2026-12-04T15:31:53Z";

interface Server {
  deployReads: number;
  cancels: number;
}

// Every field the Deploy read selects: a missing one leaves the cached read
// incomplete, and Apollo then reads the deploy again on any cache write.
function deployRow(canceled: boolean): NonNullable<DeployQuery["deploy"]> {
  return {
    __typename: "Deploy",
    id: DEPLOY,
    status: canceled ? "canceled" : "update_in_progress",
    trigger: "other",
    image: "docker.io/traefik/whoami:v1.10.3",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: null,
    runtimeChanged: null,
    settingsAvailable: null,
    buildId: "",
    commitId: "",
    commitMessage: "",
    commitCreatedAt: null,
    createdAt: STARTED_AT,
    updatedAt: canceled ? CANCELED_AT : STARTED_AT,
    startedAt: STARTED_AT,
    finishedAt: canceled ? CANCELED_AT : null,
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
    triggerDetails: {
      __typename: "DeployTriggerDetails",
      type: "manual",
      userAgent: null,
      user: null,
    },
    canceledBy: canceled
      ? {
          __typename: "EventUser",
          id: "usr-viewer",
          email: VIEWER,
          avatarDownload: null,
        }
      : null,
    canceledWithApiKey: false,
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
  };
}

// bex-api's answers: the deploy in progress until the cancel, then canceled
// by the viewer. Apollo keeps only the fields each document selects.
function serverLink(server: Server) {
  return new ApolloLink(
    (op) =>
      new Observable((sub) => {
        if (op.operationName === "Deploy") {
          server.deployReads++;
          sub.next({ data: { deploy: deployRow(server.cancels > 0) } });
        } else if (op.operationName === "CancelDeploy") {
          server.cancels++;
          sub.next({ data: { cancelDeploy: deployRow(true) } });
        } else if (op.operationName === "DeployTimelineEvents") {
          sub.next({ data: { serviceEvents: [] } });
        } else if (op.operationName === "Deploys") {
          sub.next({ data: { deploys: [] } });
        } else {
          sub.error(new Error(`unexpected ${op.operationName}`));
          return;
        }
        sub.complete();
      }),
  );
}

const advance = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("DeployDetailPage — canceled from its own page (w1/m762)", () => {
  it("reads Canceled by you as soon as the cancel answers, with no further deploy read", async () => {
    const server: Server = { deployReads: 0, cancels: 0 };
    const client = new ApolloClient({
      link: serverLink(server),
      cache: new InMemoryCache(apolloCacheConfig),
    });
    render(
      <ApolloProvider client={client}>
        <DeployDetailPage serviceId={SERVICE} deployId={DEPLOY} />
      </ApolloProvider>,
    );
    const cancel = await screen.findByRole("button", { name: "Cancel" });
    expect(screen.queryByText("Canceled by you")).toBeNull();
    const reads = server.deployReads;

    await userEvent
      .setup({ advanceTimers: vi.advanceTimersByTime })
      .click(cancel);
    await advance(0);

    expect(server.cancels).toBe(1);
    expect(screen.getByText("Canceled by you")).toBeInTheDocument();
    // The answer alone drew it: the page read the deploy no further.
    expect(server.deployReads).toBe(reads);
    // And the page now stops reading the canceled deploy.
    await advance(30_000);
    expect(server.deployReads).toBe(reads);
    expect(screen.getByText("Canceled by you")).toBeInTheDocument();
  });
});

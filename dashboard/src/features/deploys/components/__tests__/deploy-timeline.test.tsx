import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { DeployTimeline } from "../deploy-timeline";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";

// The real useDeployTimeline runs over a mocked Apollo read, so these tests
// see the DeployTimelineEvents variables the page sends.
const mockUseQuery = vi.fn();
vi.mock("@apollo/client/react", () => ({
  useQuery: (...args: unknown[]) => mockUseQuery(...args),
}));

beforeEach(() => {
  mockUseQuery.mockReset();
  mockUseQuery.mockReturnValue({
    data: { serviceEvents: [] },
    loading: false,
    error: undefined,
  });
});

const EVENTS_UNAVAILABLE =
  "Service events are unavailable; showing deploy timestamps only.";

function deploy(over: Partial<DeployView> = {}): DeployView {
  return {
    id: "dep-1",
    status: "live",
    trigger: "new_commit",
    image: "",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: true,
    runtimeChanged: null,
    settingsAvailable: null,
    commitId: "abc1234",
    commitMessage: "fix: deploy",
    commitCreatedAt: null,
    createdAt: "2026-12-08T10:00:00Z",
    updatedAt: "2026-12-08T10:01:00Z",
    startedAt: "2026-12-08T10:00:05Z",
    finishedAt: "2026-12-08T10:01:00Z",
    preDeployStatus: "",
    initialDeployHookStatus: "",
    initialDeployHookFinishedAt: null,
    failureReason: "",
    cancelReason: "",
    stallReason: "",
    failureReasonTemplate: null,
    stallReasonTemplate: null,
    cancelReasonTemplate: null,
    ...over,
  };
}

// w3-routine/228: DeployHeader owns the deploy detail page's `<h1>`, so
// DeployTimeline opens its section directly underneath at `<h2>` with no
// `h1 → h3` skip.
describe("DeployTimeline heading level (w3-routine/228)", () => {
  it("renders Status timeline as a level-2 heading in settled and loading states", () => {
    const { rerender } = render(
      <DeployTimeline serviceId="srv-1" deploy={deploy()} />,
    );
    const region = screen.getByRole("region", { name: "Status timeline" });
    expect(
      within(region).getByRole("heading", {
        level: 2,
        name: "Status timeline",
      }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 3 })).toBeNull();

    rerender(<DeployTimeline serviceId="srv-1" deploy={null} />);
    expect(
      screen.getByRole("heading", { level: 2, name: "Status timeline" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("heading", { level: 3 })).toBeNull();
  });
});

// w3-routine/251: the timeline of an open deploy asked serviceEvents for
// endTime "" (GraphQL answered an unset finishedAt as ""), the read was
// refused on every poll, and the card said events were unavailable for the
// whole deploy.
describe("DeployTimeline events window (w3-routine/251)", () => {
  it("asks for an open deploy's events with no endTime and shows no notice", () => {
    render(
      <DeployTimeline
        serviceId="srv-1"
        deploy={deploy({ status: "build_in_progress", finishedAt: "" })}
      />,
    );

    const [, options] = mockUseQuery.mock.calls[0] as [
      unknown,
      { variables: Record<string, unknown>; pollInterval: number },
    ];
    expect(options.variables).toMatchObject({
      serviceId: "srv-1",
      startTime: "2026-12-08T10:00:00Z",
    });
    expect(options.variables.endTime).toBeUndefined();
    expect(options.pollInterval).toBe(3000);
    expect(screen.queryByText(EVENTS_UNAVAILABLE)).toBeNull();
  });

  it("bounds a closed deploy's events by its finish and stops polling", () => {
    render(<DeployTimeline serviceId="srv-1" deploy={deploy()} />);

    const [, options] = mockUseQuery.mock.calls[0] as [
      unknown,
      { variables: Record<string, unknown>; pollInterval: number },
    ];
    expect(options.variables.endTime).toBe("2026-12-08T10:01:00Z");
    expect(options.pollInterval).toBe(0);
  });

  it("says events are unavailable only when the events read fails", () => {
    mockUseQuery.mockReturnValue({
      data: { serviceEvents: null },
      loading: false,
      error: new Error("bad request"),
    });

    render(
      <DeployTimeline
        serviceId="srv-1"
        deploy={deploy({ status: "build_in_progress", finishedAt: null })}
      />,
    );

    expect(screen.getByText(EVENTS_UNAVAILABLE)).toBeInTheDocument();
  });
});

import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { DeployTimeline } from "../deploy-timeline";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";

const mockUseDeployTimeline = vi.fn(
  (..._args: unknown[]): { events: never[]; error: Error | undefined } => ({
    events: [],
    error: undefined,
  }),
);
vi.mock("@/features/deploys/hooks/use-deploy-timeline", () => ({
  useDeployTimeline: (...args: unknown[]) => mockUseDeployTimeline(...args),
}));

function deploy(over: Partial<DeployView> = {}): DeployView {
  return {
    id: "dep-1",
    status: "live",
    trigger: "new_commit",
    image: "",
    imageSha: "",
    rollbackOf: "",
    buildAvailable: true,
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

// w3-routine/251: an open deploy's GraphQL finishedAt arrives as "", which the
// events read refuses as an endTime; the timeline asks with no end bound, and
// says events are unavailable only when the read itself failed.
describe("DeployTimeline window and events notice (w3-routine/251)", () => {
  beforeEach(() => {
    mockUseDeployTimeline.mockClear();
    mockUseDeployTimeline.mockReturnValue({ events: [], error: undefined });
  });

  it("asks an open deploy's events with no end bound and shows no notice", () => {
    render(
      <DeployTimeline
        serviceId="srv-1"
        deploy={deploy({ status: "update_in_progress", finishedAt: "" })}
      />,
    );

    expect(mockUseDeployTimeline).toHaveBeenCalledWith(
      "srv-1",
      "dep-1",
      "2026-12-08T10:00:00Z",
      undefined,
      false,
    );
    expect(
      screen.queryByText(/Service events are unavailable/),
    ).not.toBeInTheDocument();
  });

  it("shows the notice when the events read fails", () => {
    mockUseDeployTimeline.mockReturnValue({
      events: [],
      error: new Error("events read failed"),
    });

    render(<DeployTimeline serviceId="srv-1" deploy={deploy()} />);

    expect(
      screen.getByText(/Service events are unavailable/),
    ).toBeInTheDocument();
  });
});

import { describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { DeployTimeline } from "../deploy-timeline";
import type { DeployView } from "@/features/deploys/hooks/use-deploy";

vi.mock("@/features/deploys/hooks/use-deploy-timeline", () => ({
  useDeployTimeline: () => ({ events: [], error: undefined }),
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

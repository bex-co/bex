import { describe, expect, it } from "vitest";
import { deployLogDownload } from "../deploy-log-download";

// w4/m885: a deploy page's Download logs, as Render's service and cron job
// deploy pages (DeployContainer, CronJobDeployContainer) build it.

const deploy = {
  id: "dep-1",
  createdAt: "2026-12-09T14:30:00.000Z",
  commitId: "abc1234def5678",
};

describe("deployLogDownload", () => {
  it("reads a minute either side of the deploy, its own build and pre-deploy lines and the service's output", () => {
    expect(
      deployLogDownload({
        serviceId: "srv-web",
        serviceName: "My Web",
        deploy,
        end: "2026-12-09T14:40:00.000Z",
        buildEnd: "2026-12-09T14:40:05.000Z",
        hasPreDeploy: true,
      }),
    ).toEqual({
      retentionResource: "srv-web",
      start: "2026-12-09T14:29:00.000Z",
      end: "2026-12-09T14:41:00.000Z",
      fileName: "my-web-deploy-abc1234-2026-12-09-1430.log",
      legs: [
        {
          resource: "srv-web",
          deployId: "dep-1",
          type: "build",
          end: "2026-12-09T14:41:05.000Z",
        },
        { resource: "srv-web", deployId: "dep-1", type: "predeploy" },
        { resource: "srv-web", type: "app" },
      ],
    });
  });

  it("reads on to now while the deploy runs, with no pre-deploy leg it never had", () => {
    const target = deployLogDownload({
      serviceId: "srv-web",
      serviceName: "web",
      deploy,
      end: undefined,
      buildEnd: undefined,
      hasPreDeploy: false,
    });
    expect(target?.end).toBeNull();
    expect(target?.legs.map((leg) => [leg.type, leg.end])).toEqual([
      ["build", undefined],
      ["app", undefined],
    ]);
  });

  it("leaves out a commit an image-backed deploy does not have", () => {
    expect(
      deployLogDownload({
        serviceId: "srv-web",
        serviceName: "web",
        deploy: { ...deploy, commitId: "" },
        end: undefined,
        buildEnd: undefined,
        hasPreDeploy: false,
      })?.fileName,
    ).toBe("web-deploy-2026-12-09-1430.log");
  });

  it("offers nothing until the deploy is read", () => {
    expect(
      deployLogDownload({
        serviceId: "srv-web",
        serviceName: "web",
        deploy: null,
        end: undefined,
        buildEnd: undefined,
        hasPreDeploy: false,
      }),
    ).toBeUndefined();
  });
});

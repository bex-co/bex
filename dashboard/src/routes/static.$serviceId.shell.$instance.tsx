import { createFileRoute } from "@tanstack/react-router";

/**
 * A static site's Shell on one instance, Render's `/shell/:instanceId`
 * (w4/840), which draws the same `ServiceShellStarter` as `/shell`. The Shell
 * route draws the page, so this one draws nothing.
 */
export const Route = createFileRoute("/static/$serviceId/shell/$instance")({});

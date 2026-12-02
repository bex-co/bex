import { createFileRoute } from "@tanstack/react-router";

/**
 * A service's Shell on one instance, Render's `/shell/:instanceId`
 * (w1/m691). `$instance` is the instance id's last segment; its whole id
 * works too. The Shell route draws the page and reads it, so this one draws
 * nothing.
 */
export const Route = createFileRoute("/services/$serviceId/shell/$instance")(
  {},
);

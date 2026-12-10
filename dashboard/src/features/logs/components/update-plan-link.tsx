import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";

/**
 * A link to the plan page that comes back here after the change, as Render's
 * `/billing/update-plan` with `afterPlanUpdate` does: the Request logs
 * tooltip's Upgrade your plan (w3/122) and the empty explorer's upgrading
 * your plan (w4/m884).
 */
export function UpdatePlanLink({ children }: { children: ReactNode }) {
  return (
    <Link
      to="/billing/update-plan"
      state={(previous) => ({
        ...previous,
        afterPlanUpdate:
          typeof window === "undefined" ? undefined : window.location.pathname,
      })}
      className="underline underline-offset-2"
    >
      {children}
    </Link>
  );
}

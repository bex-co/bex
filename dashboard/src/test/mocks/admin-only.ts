// Who asks a datastore's or an environment group's admin-only controls
// (w4/m594), as useAdminOnlyActions answers each: an Admin (nothing refused), a
// Developer in a protected environment (Render's admin-only reason), or a
// Viewer (the role reason). The hook itself is mocked in test/setup.ts.
import { vi } from "vitest";
import {
  useAdminOnlyActions,
  useAdminOnlyGates,
  type AdminOnlyGate,
} from "@/features/capabilities/hooks/use-admin-only-actions";

export type AdminOnlyCaller = "admin" | "developer" | "viewer";

export const ADMIN_ONLY_REASON = "This action is limited to admins.";
export const ROLE_REASON =
  "Your role can’t perform this action. Ask a workspace admin.";

const REASONS: Record<AdminOnlyCaller, string | undefined> = {
  admin: undefined,
  developer: ADMIN_ONLY_REASON,
  viewer: ROLE_REASON,
};

/** Makes every admin-only check answer `caller`'s settled reason. */
export function adminOnlyAs(caller: AdminOnlyCaller) {
  const reason = REASONS[caller];
  vi.mocked(useAdminOnlyActions).mockReturnValue(() => reason);
  adminOnlyGate({ reason, refused: reason !== undefined });
}

/** An action's check still running: it holds the buttons and refuses nothing. */
export const CHECKING: AdminOnlyGate = {
  reason: "Checking whether you can perform this action…",
  refused: false,
};

/** Makes every form's and card's gate answer `gate`. */
export function adminOnlyGate(gate: AdminOnlyGate) {
  vi.mocked(useAdminOnlyGates).mockReturnValue(() => gate);
}

import {
  useAdminOnlyGates,
  type AdminOnlyGate,
} from "@/features/capabilities/hooks/use-admin-only-actions";
import { useSettingsDenied } from "@/features/capabilities/hooks/use-settings-denied";

/**
 * Whether the caller may change what an Info card holds (w6/448): the role's
 * confirmed denial first, which is known before the card mounts, then the
 * database's own decision, which a protected environment keeps to Admins
 * (w4/m594, w5/m1056). `refused` draws Render's no-permission card; any other
 * `reason` holds the buttons, a check still running included. A decision that
 * reads whether the database is suspended names it, so a resume asks again.
 */
export function useDatabaseCardGate(
  id: string,
  action: "manage_credentials" | "update_ip_allow_list",
  suspended?: boolean,
): AdminOnlyGate {
  const settings = useSettingsDenied();
  const own = useAdminOnlyGates("database", id, suspended);
  return settings.denied
    ? { refused: true, reason: settings.reason }
    : own(action);
}

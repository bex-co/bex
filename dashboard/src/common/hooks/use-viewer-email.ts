import { useRootContext } from "@/common/hooks/use-root-context";
import { normalizeEmail } from "@/features/avatars/lib/avatar-utils";

/**
 * The signed-in viewer's email, from their Kratos session (bex's identity
 * traits are `{ email, name? }`); null while no session is known. The rows
 * that name a person say "by you" when it is this one (a cron run's
 * "Triggered by you", a deploy's "Manually deployed by you via Dashboard").
 */
export function useViewerEmail(): string | null {
  const { session } = useRootContext();
  const traits = session?.identity?.traits as { email?: string } | undefined;
  return traits?.email ?? null;
}

/** Whether `email` is the viewer's own, ignoring case and spaces. */
export function isViewerEmail(
  email: string | null | undefined,
  viewerEmail: string | null,
): boolean {
  const key = normalizeEmail(email);
  return Boolean(key && viewerEmail && key === normalizeEmail(viewerEmail));
}

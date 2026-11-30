import { useEffect } from "react";
import {
  createFileRoute,
  useNavigate,
  useRouterState,
} from "@tanstack/react-router";
import { requireAuth } from "@/common/lib/auth/auth";
import {
  preserveSuffix,
  redirectPreservingSuffix,
  splatParts,
} from "@/common/lib/render-alias";
import { WorkspaceAliasSkeleton } from "@/common/components/route-skeletons";
import {
  AccessDenied,
  ResourceStatePage,
} from "@/common/components/resource-not-found";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  UpdatePlanConfirmPageSkeleton,
  UpdatePlanPageSkeleton,
} from "@/features/workspaces/components/update-plan-skeletons";
import {
  AFTER_PLAN_UPDATE_BILLING,
  validateUpdatePlanSearch,
} from "@/features/workspaces/lib/update-plan";

/**
 * Render's workspace-scoped URL scheme (w1/m45, live capture 2026-07-16 —
 * docs/render-artifacts/dashboard-routes.md § Workspace/user/create scheme):
 * `/w/settings` (id-less; Render canonicalizes it to the current workspace)
 * and `/w/{tea-id}/…` (settings, billing). bex's workspace pages are
 * switcher-driven, so a NAMED tea-id must first become the switcher's
 * selection — a bare redirect would silently show a DIFFERENT workspace
 * whenever the switcher points elsewhere, the confused-deputy shape the
 * backend's resolver refuses. The selection is membership-checked against the
 * switcher's own list (which only ever contains memberships): a foreign or
 * unknown id keeps its URL and draws Access denied with the id (w3/m706),
 * never a silent fallback to the caller's own workspace.
 */
export const Route = createFileRoute("/w/$")({
  staticData: { chrome: true },
  beforeLoad: (args) => {
    // No-arg requireAuth: `next` is the requested href, so after login the
    // browser comes back through the alias and the named workspace still gets
    // selected.
    requireAuth()(args);
    const parts = splatParts(args.params._splat);
    // Id-less forms need no selection change — pure redirects.
    if (parts.length === 0 || parts[0] === "settings") {
      redirectPreservingSuffix("/workspace/settings", args.location);
    }
  },
  component: WorkspaceAliasPage,
});

/** The bex landing for each Render workspace sub-page. Billing lands on bex's
 *  own /billing page (renamed from /usage in w5/m70; the usage API keeps its
 *  ADR023 name); the bare workspace root is the overview; unknown sub-pages
 *  fall back to settings — the workspace-scoped page that exists. */
function landingFor(
  sub: string | undefined,
): "/" | "/billing" | "/workspace/settings" {
  if (sub === undefined) return "/";
  if (sub === "billing") return "/billing";
  return "/workspace/settings";
}

/** Render's plan pages under a workspace's billing (w3/m708). */
const PLAN_PAGES = {
  "update-plan": "/billing/update-plan",
  "update-plan-confirm": "/billing/update-plan-confirm",
  "update-plan-preview": "/billing/update-plan-preview",
} as const;

/** The plan page `/w/<tea-id>/billing/<page>` names, if it names one. */
function planPageFor(
  sub: string | undefined,
  page: string | undefined,
): (typeof PLAN_PAGES)[keyof typeof PLAN_PAGES] | undefined {
  return sub === "billing" &&
    page !== undefined &&
    Object.hasOwn(PLAN_PAGES, page)
    ? PLAN_PAGES[page as keyof typeof PLAN_PAGES]
    : undefined;
}

function WorkspaceAliasPage() {
  const { _splat } = Route.useParams();
  const navigate = useNavigate();
  const { workspaces, loading, currentWorkspaceId, setCurrentWorkspaceId } =
    useWorkspace();

  const [teaId, sub, page] = splatParts(_splat);
  const isMember = workspaces.some((w) => w.id === teaId);
  const planPage = planPageFor(sub, page);
  const search = useRouterState({ select: (s) => s.location.search });
  const href = useRouterState({ select: (s) => s.location.href });
  const hash = useRouterState({ select: (s) => s.location.hash });

  useEffect(() => {
    if (loading || !isMember) return;
    if (teaId !== currentWorkspaceId) setCurrentWorkspaceId(teaId);
    if (planPage) {
      // The plan page keeps its query and hash, and returns to Billing when it
      // names no `next`, as Render's `/w/<id>/billing/update-plan` does.
      void navigate({
        to: planPage,
        search: validateUpdatePlanSearch(search),
        hash: hash || undefined,
        state: AFTER_PLAN_UPDATE_BILLING,
        replace: true,
      });
      return;
    }
    // Keep the incoming query and hash as `/w/settings` does (w3/147), so
    // `/w/<tea-id>/settings#team-members` and `/w/<tea-id>/billing#free-usage`
    // reach their section after the workspace switch.
    void navigate({
      href: preserveSuffix(landingFor(sub), href),
      replace: true,
    });
  }, [
    loading,
    isMember,
    teaId,
    sub,
    planPage,
    search,
    href,
    hash,
    currentWorkspaceId,
    setCurrentWorkspaceId,
    navigate,
  ]);

  // A foreign or unknown workspace id draws Access denied in place, as
  // Render's pages do for a workspace the caller is not in (w3/m706) — still
  // never a silent fallback to the caller's own workspace.
  if (!loading && !isMember) {
    return (
      <ResourceStatePage>
        <AccessDenied id={teaId} joinHintWorkspaceId={teaId} />
      </ResourceStatePage>
    );
  }

  // Preserve the exact destination geometry throughout: while membership
  // resolves and while a member selection lands.
  const destination =
    sub === "billing" ? "billing" : sub === undefined ? "overview" : "settings";
  return (
    <WorkspaceAliasSkeleton
      destination={destination}
      page={
        planPage === "/billing/update-plan" ? (
          <UpdatePlanPageSkeleton />
        ) : planPage ? (
          <UpdatePlanConfirmPageSkeleton />
        ) : undefined
      }
    />
  );
}

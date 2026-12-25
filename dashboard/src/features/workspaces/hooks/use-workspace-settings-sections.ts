import { useContext } from "react";
import type { ApolloClient } from "@apollo/client";
import { getApolloContext } from "@apollo/client/react";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import {
  WorkspaceNonCompliantMembersDocument,
  WorkspaceOrganizationLoginMethodsDocument,
} from "@/graphql/definitions";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  LOGIN_REQUIREMENT_ENUM,
  workspaceRequires,
} from "@/features/workspaces/lib/login-requirements";
import { workspaceShape } from "@/features/workspaces/lib/selection";
import {
  workspaceSettingsSections,
  type WorkspaceSettingsSectionId,
} from "@/features/workspaces/lib/settings-sections";
import {
  proFeaturesPlan,
  type OrganizationPlanOwner,
  type WorkspaceView,
} from "@/features/workspaces/types";

/** Workspace Settings' sections, and what their loading frames draw from. */
export interface WorkspaceSettingsFrame {
  sections: WorkspaceSettingsSectionId[];
  /** The General card's org-plan note on a secondary workspace (w7/m464). */
  planOwner: OrganizationPlanOwner | null;
  workspaceName: string | undefined;
  /** The workspace is known to be below Pro, so the 2FA and Google login
   *  cards carry their plan notice (w7/070, w7/m465) and the Team card its
   *  upgrade wall (w10/081). */
  belowPro: boolean;
  /** Whether the caller manages the selected workspace (`can_manage`), as
   *  the ready cards read it, or null while capabilities are checking. A
   *  non-admin's cards draw the Admin-only notes in place of the Admin's
   *  editors, Save buttons and Invite, and no Audit Logs (w7/094); an
   *  unknown role keeps the Admin's frame. */
  canManage: boolean | null;
  /** The caller is known not to view billing details (`can_view_billing`, a
   *  Contributor or a Viewer): Settings → Agents' spend section reads the
   *  role's reason with no figure lines (w9/144). */
  billingDenied: boolean;
  /** The workspace's org, once known: an org that requires 2FA or Google
   *  login gives that card its "required by" note (w7/m466). */
  organization: WorkspaceView["organization"];
  /** The org's allowed login methods (w1/m792) as the cache last read them
   *  for the workspace's Google login card; null when never read. */
  organizationLoginMethods: readonly string[] | null;
  /** Whether the workspace requires 2FA and Google login, once the caller is
   *  known not to be an admin of a workspace already loaded: those cards then
   *  show the state as a badge, not a switch, so they hold the badge's box
   *  (w7/089). Null while the caller may be an admin or the workspace is
   *  not loaded. */
  loginRequirementStatus: Readonly<
    Record<WorkspaceLoginRequirement, boolean>
  > | null;
  /** The notice under each enforced requirement (w1/m647), for a caller who
   *  may be an admin of a workspace already loaded: how many members do not
   *  meet it, as the cache last read it, else 0 (the all-compliant shape);
   *  null where the card draws no notice. */
  loginRequirementNotice: Readonly<
    Record<WorkspaceLoginRequirement, number | null>
  >;
}

/** How many members did not meet `requirement` when it was last read, or
 *  null when it was never read. */
function cachedNonCompliantCount(
  client: ApolloClient | undefined,
  workspaceId: string,
  requirement: WorkspaceLoginRequirement,
): number | null {
  const cached = client?.readQuery({
    query: WorkspaceNonCompliantMembersDocument,
    variables: {
      workspaceId,
      requirement: LOGIN_REQUIREMENT_ENUM[requirement],
    },
  });
  return cached?.workspaceNonCompliantMembers.length ?? null;
}

/** The sections Workspace Settings has for this caller, in order, from what
 *  the shell knows: the page, its navigation and its loading frame all read
 *  them here (w27/m1141).
 *
 *  While the role is not known yet, a section it decides is in the list, and
 *  the page holds its place with the card's own frame, so nothing below moves
 *  for a member who has it: Build Pipeline, for members who may view billing
 *  details (Admin, Developer, Billing; w9/m620); Audit Logs, which only admins
 *  read (`can_manage`); and an org workspace's Workspace privacy, its admins'
 *  (w7/m464). The Delete card is every caller's (w10/074).
 *
 *  Workspace privacy and the org-plan note belong to an org workspace, so
 *  they wait for the workspace itself: most workspaces are standalone, and
 *  keeping them while it loads would draw for nearly everyone a card the
 *  ready page then drops.
 *
 *  Before the list arrives (a direct load), the workspace is what the last
 *  visit stored beside the selection cookie (w3/073), captured once in the
 *  root route so SSR and client hydration render the same pending frame even
 *  if a background effect writes the cookie in flight (w3-routine/229). A
 *  first visit has nothing stored and keeps the standalone default. */
export function useWorkspaceSettingsSections(): WorkspaceSettingsFrame {
  const {
    currentWorkspace,
    persistedWorkspaceShape = null,
    workspaces,
  } = useWorkspace();
  const capabilities = useCapabilities();
  // The cache, read without throwing: a frame drawn outside the client's
  // provider takes the all-compliant shape.
  const { client } = useContext(getApolloContext());
  const shape = currentWorkspace
    ? workspaceShape(currentWorkspace, workspaces)
    : workspaces.length === 0
      ? persistedWorkspaceShape
      : null;
  // A denial holds through the re-check a tab's focus starts, or a section
  // the caller may not see would show for one round trip.
  const canManage = capabilities.denied("can_manage")
    ? false
    : capabilities.loading
      ? null
      : capabilities.canManage;
  const billingDenied = capabilities.denied("can_view_billing");
  const notice = (requirement: WorkspaceLoginRequirement) =>
    currentWorkspace &&
    canManage !== false &&
    workspaceRequires(requirement, currentWorkspace)
      ? (cachedNonCompliantCount(client, currentWorkspace.id, requirement) ?? 0)
      : null;
  return {
    sections: workspaceSettingsSections({
      privacy: shape?.organization != null && canManage !== false,
      "build-pipeline":
        !billingDenied && (capabilities.canViewBilling || capabilities.loading),
      // The list's role is "admin" for every member, so it decides only until
      // capabilities do (w7/094).
      "audit-logs": canManage !== false && (!shape || shape.role === "admin"),
    }),
    planOwner: shape?.planOwner ?? null,
    workspaceName: currentWorkspace?.name,
    belowPro: shape != null && !proFeaturesPlan(shape.plan),
    canManage,
    billingDenied,
    organization: shape?.organization ?? null,
    organizationLoginMethods: currentWorkspace
      ? (client?.readQuery({
          query: WorkspaceOrganizationLoginMethodsDocument,
          variables: { id: currentWorkspace.id },
        })?.workspace?.organization?.allowedLoginMethods ?? null)
      : null,
    loginRequirementStatus:
      currentWorkspace && canManage === false
        ? {
            twoFactor: workspaceRequires("twoFactor", currentWorkspace),
            googleLogin: workspaceRequires("googleLogin", currentWorkspace),
          }
        : null,
    loginRequirementNotice: {
      twoFactor: notice("twoFactor"),
      googleLogin: notice("googleLogin"),
    },
  };
}

// The dashboard's view of bex-api's organizations (w7/m464,
// docs/ADR115-organizations.md): a Scale or Enterprise workspace is the primary
// of an org that holds unlimited workspaces on its plan. Roles are Render's
// Owner, Member and Guest; an org workspace is Public or Invite-only.

import type { OrganizationFieldsFragment } from "@/graphql/definitions";
import {
  DEFAULT_WORKSPACE_PRIVACY,
  toWorkspacePrivacy,
  type WorkspacePrivacy,
} from "@/features/workspaces/types";
import type { SortState } from "@/features/projects/lib/resource-sort";

type NonNullableFields<T> = { [Field in keyof T]: NonNullable<T[Field]> };

type RawOrganizationWorkspace =
  NonNullableFields<OrganizationFieldsFragment>["workspaces"][number];

/** An org workspace, its privacy read once (`toOrganization`). */
export type OrganizationWorkspace = Omit<
  RawOrganizationWorkspace,
  "privacy"
> & {
  privacy: WorkspacePrivacy;
};

export type Organization = Omit<
  NonNullableFields<OrganizationFieldsFragment>,
  "workspaces"
> & {
  workspaces: OrganizationWorkspace[];
};

/**
 * bex-api's org, each workspace's privacy string read as a setting. bex-api
 * answers a field null only to a change made with a token that may not read it
 * (w36/045), never to the dashboard's session.
 */
export function toOrganization(raw: OrganizationFieldsFragment): Organization {
  return {
    ...raw,
    plan: raw.plan ?? "",
    primaryWorkspaceId: raw.primaryWorkspaceId ?? "",
    viewerRole: raw.viewerRole ?? "",
    createdAt: raw.createdAt ?? "",
    workspaces: (raw.workspaces ?? []).map((workspace) => ({
      ...workspace,
      privacy:
        toWorkspacePrivacy(workspace.privacy) ?? DEFAULT_WORKSPACE_PRIVACY,
    })),
  };
}

/** Render's org roles, in the order the role select lists them. */
export const ORGANIZATION_ROLES = ["OWNER", "MEMBER", "GUEST"] as const;
export type OrganizationRole = (typeof ORGANIZATION_ROLES)[number];

/** bex-api's role string (either case), or null for one it does not send. */
export function toOrganizationRole(
  value: string | null | undefined,
): OrganizationRole | null {
  const upper = value?.toUpperCase();
  return ORGANIZATION_ROLES.find((role) => role === upper) ?? null;
}

/**
 * `organizationId`'s entry in a list of the caller's orgs (the switcher's
 * `organizations`, which the chrome has already loaded), if the list holds
 * it: where the org pages' loader and skeletons, and a workspace's
 * "required by" note, read the caller's org role before the org itself loads.
 */
export function findOrganization<T extends { id: string }>(
  organizations: readonly T[] | undefined,
  organizationId: string | null | undefined,
): T | undefined {
  return organizationId
    ? organizations?.find((org) => org.id === organizationId)
    : undefined;
}

/** How many of the org's workspaces the caller is in: their own row's
 *  Workspaces count on the Members tab, known before the list loads. */
export function viewerWorkspaceCount(
  workspaces: readonly Pick<OrganizationWorkspace, "viewerIsMember">[],
): number {
  return workspaces.filter((workspace) => workspace.viewerIsMember).length;
}

export const ORGANIZATION_ROLE_LABEL_KEYS: Record<OrganizationRole, string> = {
  OWNER: "organizations.roleOwner",
  MEMBER: "organizations.roleMember",
  GUEST: "organizations.roleGuest",
};

/** The org tables' columns, before each one's row-actions head. */
export const WORKSPACE_COLUMN_KEYS = [
  "organizations.colWorkspace",
  "organizations.colPrivacy",
] as const;
/** The Members tab's columns, Render's (w10/075): each one's label and the
 *  key it sorts by. */
export const MEMBER_COLUMNS = [
  { label: "organizations.colMemberEmail", sort: "email" },
  { label: "organizations.colWorkspaces", sort: "workspaces" },
] as const;
export type MemberSortKey = (typeof MEMBER_COLUMNS)[number]["sort"];

/** The Members tab's order until a head is pressed, which its loading frame
 *  shows too. */
export const DEFAULT_MEMBER_SORT: SortState<MemberSortKey> = {
  key: "email",
  direction: "ascending",
};

/** The badge Render draws beside a member's email: Owner or Guest; a Member
 *  has none. */
export function organizationRoleBadgeKey(
  role: OrganizationRole | null,
): string | undefined {
  return role && role !== "MEMBER"
    ? ORGANIZATION_ROLE_LABEL_KEYS[role]
    : undefined;
}

/** The org's three pages, by the last part of their address. */
export type OrganizationSection = "workspaces" | "members" | "settings";

import type { ReactNode } from "react";
import { Link, useParams } from "@tanstack/react-router";
import { Lock, MoreHorizontal, Plus, UserPlus } from "lucide-react";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import { Region } from "@/common/components/skeleton-frame";
import { Button } from "@/common/components/ui/button";
import { Card, CardContent } from "@/common/components/ui/card";
import { Label } from "@/common/components/ui/label";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableRow,
} from "@/common/components/ui/table";
import {
  PanelCenteredState,
  PanelTableHeader,
} from "@/common/components/panel-states";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DEFAULT_WORKSPACE_PRIVACY,
  WORKSPACE_PRIVACY_KEYS,
  WORKSPACE_PRIVACY_OPTIONS,
  workspacePlanNameKey,
} from "@/features/workspaces/types";
import { WorkspacePrivacyOption } from "@/features/workspaces/components/workspace-privacy-card-skeleton";
import { AuditLogExportFrame } from "@/features/audit/components/audit-log-panel-skeleton";
import { useCachedOrganization } from "@/features/organizations/hooks/use-cached-organization";
import { useOwnIdentity } from "@/features/team/hooks/use-own-identity";
import { MemberSearchField } from "@/features/team/components/member-controls";
import { OrganizationPageHeader } from "@/features/organizations/components/organization-page-header";
import {
  OrganizationWorkspacesCardHeader,
  WORKSPACE_ROW_CLASS,
} from "@/features/organizations/components/organization-workspaces-frame";
import {
  WORKSPACE_ROW_ACTION_KEYS,
  workspaceRowActions,
} from "@/features/organizations/lib/workspace-row-actions";
import {
  MEMBER_ROW_CLASS,
  OrganizationMembersCardHeader,
  OrganizationMembersForbidden,
  OrganizationMembersTableHeader,
  OrganizationMembersTabs,
} from "@/features/organizations/components/organization-members-frame";
import { DEFAULT_MEMBER_SORT } from "@/features/organizations/lib/member-sort";
import {
  NAME_ROW_CLASS,
  OrganizationApiKeysFrame,
  OrganizationAuditLogKeysSection,
  OrganizationAuditLogsCardHeader,
  OrganizationAuditNoPermission,
  OrganizationKeysNoPermission,
  LoginMethodCheckboxes,
  OrganizationSecuritySetting,
  SecuritySettingButtons,
  TwoFactorSelect,
  OrganizationNameCardHeader,
  OrganizationSecurityCardHeader,
  OrganizationSecurityOwnerOnly,
} from "@/features/organizations/components/organization-settings-frame";
import { useOrganizationLoginBlock } from "@/features/workspaces/hooks/use-workspace-login-block";
import {
  selectionOf,
  twoFactorChoiceOf,
} from "@/features/organizations/lib/organization-login-methods";
import {
  organizationRoleBadgeKey,
  WORKSPACE_COLUMN_KEYS,
  toOrganizationRole,
  viewerWorkspaceCount,
  type Organization,
  type OrganizationRole,
  type OrganizationSection,
  type OrganizationWorkspace,
} from "@/features/organizations/types";

/**
 * The org pages' pending frames (w7/m464), kept out of the pages' modules so
 * the route tree loads them up front (w3/066). Each is
 * the ready page's own frame: the header with the name and role as bars, the
 * static navigation and card headers, and the ready rows' boxes. What depends
 * on the caller's role (create, invite, rename, the audit log) is read from
 * the cache: the org's own entry, else the caller's `organizations` list the
 * shell fetches at every width (w4/706); with neither, the frame draws only
 * what every role sees.
 */

const PLACEHOLDER_WORKSPACE = "workspace-name";

type SkeletonWorkspace = Pick<
  OrganizationWorkspace,
  "primary" | "privacy" | "viewerIsMember"
>;

/** With nothing cached, the one row every org shows: its primary. */
const DEFAULT_WORKSPACES: SkeletonWorkspace[] = [
  { primary: true, privacy: DEFAULT_WORKSPACE_PRIVACY, viewerIsMember: true },
];

function useSkeletonOrganization(organizationId: string): {
  organization: Organization | undefined;
  role: OrganizationRole | null;
  workspaces: readonly SkeletonWorkspace[];
} {
  const organization = useCachedOrganization(organizationId);
  return {
    organization,
    role: toOrganizationRole(organization?.viewerRole),
    workspaces: organization?.workspaces.length
      ? organization.workspaces
      : DEFAULT_WORKSPACES,
  };
}

/** The Workspaces card while the org loads: its rows' boxes and actions. */
export function OrganizationWorkspacesCardSkeleton({
  organizationId,
}: {
  organizationId: string;
}) {
  const { t } = useTranslations();
  const { role, workspaces } = useSkeletonOrganization(organizationId);
  return (
    <Card aria-hidden="true" data-testid="organization-workspaces-skeleton">
      <OrganizationWorkspacesCardHeader
        action={
          role === "OWNER" ? (
            <ReservedButton variant="default" size="sm">
              <Plus />
              {t("organizations.newWorkspace")}
            </ReservedButton>
          ) : null
        }
      />
      <CardContent>
        <Table>
          <PanelTableHeader
            columns={WORKSPACE_COLUMN_KEYS.map((key) => t(key))}
          />
          <TableBody>
            {workspaces.map((workspace, index) => (
              <TableRow key={index} className={WORKSPACE_ROW_CLASS}>
                <TableCell className="w-full max-w-0">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <Skeleton className="size-5 shrink-0 rounded-full" />
                    <span className="relative min-w-0 max-w-full break-words font-medium">
                      <ReservedText>{PLACEHOLDER_WORKSPACE}</ReservedText>
                    </span>
                    {workspace.primary ? (
                      <ReservedBadge variant="outline">
                        {t("organizations.primary")}
                      </ReservedBadge>
                    ) : null}
                  </div>
                </TableCell>
                <TableCell>
                  <span className="relative inline-flex items-center gap-1.5 whitespace-nowrap text-sm">
                    <span className="invisible size-4" />
                    <ReservedText>
                      {t(WORKSPACE_PRIVACY_KEYS[workspace.privacy].label)}
                    </ReservedText>
                  </span>
                </TableCell>
                <TableCell className="text-right whitespace-nowrap">
                  <div className="inline-flex gap-2">
                    {workspaceRowActions(role, workspace).map((action) => (
                      <ReservedButton key={action} variant="outline" size="sm">
                        {t(WORKSPACE_ROW_ACTION_KEYS[action])}
                      </ReservedButton>
                    ))}
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  );
}

/**
 * The Members tab while it loads, under the Members and Pending invites tabs
 * (Members chosen): the search field, the sortable header and the one row
 * every org's list holds for the caller, their own: the avatar and the
 * caller's email from the session in the box of the link that opens their
 * details, "(you)", an Owner's badge, how many of the org's workspaces the
 * caller is in (`workspaces`, the cached org's own count), and the row menu's
 * box: its View details is the only item, since nobody changes their own role
 * or removes themselves. The email and the count are the ready row's own
 * words, so the row wraps as it will at phone width (w1/185).
 */
export function OrganizationMembersTableFrame({
  role,
  workspaces,
}: {
  role: OrganizationRole | null;
  workspaces: number;
}) {
  const { t } = useTranslations();
  const { email } = useOwnIdentity();
  const badge = organizationRoleBadgeKey(role);
  return (
    <OrganizationMembersTabs value="members" invitesDisabled>
      {/* The ready tab's own search field and sortable header, inert. */}
      <div inert className="space-y-6">
        <MemberSearchField />
        <Table>
          <OrganizationMembersTableHeader
            sort={DEFAULT_MEMBER_SORT}
            onSort={() => {}}
          />
          <TableBody>
            <TableRow className={MEMBER_ROW_CLASS}>
              <TableCell className="w-full max-w-0">
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  {/* The box of the ready row's link: its avatar and email. */}
                  <div
                    data-slot="member-details-link"
                    className="inline-flex min-w-0 max-w-full items-center gap-2 rounded-sm"
                  >
                    <Skeleton className="size-5 shrink-0 rounded-full" />
                    <span className="relative min-w-0 break-words">
                      <ReservedText>
                        <EmailText>{email}</EmailText>
                      </ReservedText>
                    </span>
                  </div>
                  <span className="relative shrink-0">
                    <ReservedText>{t("team.youSuffix")}</ReservedText>
                  </span>
                  {badge ? (
                    <ReservedBadge variant="secondary">
                      {t(badge)}
                    </ReservedBadge>
                  ) : null}
                </div>
              </TableCell>
              <TableCell className="whitespace-nowrap text-sm tabular-nums">
                <span className="relative">
                  <ReservedText>{String(workspaces)}</ReservedText>
                </span>
              </TableCell>
              <TableCell className="text-right">
                <ReservedButton variant="ghost" size="icon">
                  <MoreHorizontal />
                </ReservedButton>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
      </div>
    </OrganizationMembersTabs>
  );
}

/** The Members card while the org loads, in the caller's role's shape. */
export function OrganizationMembersCardSkeleton({
  organizationId,
}: {
  organizationId: string;
}) {
  const { t } = useTranslations();
  const { role, workspaces } = useSkeletonOrganization(organizationId);
  return (
    <Card aria-hidden="true" data-testid="organization-members-skeleton">
      <OrganizationMembersCardHeader
        action={
          role === "OWNER" ? (
            <ReservedButton variant="outline" size="sm">
              <UserPlus />
              {t("organizations.invite")}
            </ReservedButton>
          ) : null
        }
      />
      <CardContent className="space-y-6">
        {role === "GUEST" ? (
          <div inert>
            <OrganizationMembersForbidden />
          </div>
        ) : (
          <OrganizationMembersTableFrame
            role={role}
            workspaces={viewerWorkspaceCount(workspaces)}
          />
        )}
      </CardContent>
    </Card>
  );
}

/**
 * The Settings cards while the org loads: the name card (Save for an Owner,
 * the Owners-only note otherwise), Security (w1/m792) and Audit Logs: for an
 * Owner the export row's frame and the API keys table's (w1/m657), for anyone
 * else Render's no-permission texts. Security draws, for an Owner or a role
 * not yet known, both of Render's settings as themselves (headings,
 * descriptions, the checkboxes and the dropdown read-only, with the cached
 * org's values when it is known, and Edit); for a Member or Guest the one
 * notice they read in its place.
 */
export function OrganizationSettingsSkeleton({
  organizationId,
}: {
  organizationId: string;
}) {
  const { t } = useTranslations();
  const { organization, role } = useSkeletonOrganization(organizationId);
  const readOnly = role !== null && role !== "OWNER";
  return (
    <>
      <Region name="organization-name">
        <Card aria-hidden="true" data-testid="organization-name-skeleton">
          <OrganizationNameCardHeader />
          <CardContent className="space-y-2">
            <div className={NAME_ROW_CLASS}>
              <div className="min-w-0 flex-1 space-y-2">
                <Label>{t("organizations.fieldName")}</Label>
                <Skeleton className="h-9 w-full" />
              </div>
              {role === "OWNER" ? (
                <ReservedButton variant="default">
                  {t("organizations.nameSave")}
                </ReservedButton>
              ) : null}
            </div>
            {readOnly ? (
              <p className="text-xs text-muted-foreground">
                {t("organizations.nameOwnerOnly")}
              </p>
            ) : null}
          </CardContent>
        </Card>
      </Region>
      <Region name="organization-security">
        <Card aria-hidden="true" data-testid="organization-security-skeleton">
          <OrganizationSecurityCardHeader />
          <CardContent className="space-y-8">
            {readOnly ? (
              <OrganizationSecurityOwnerOnly />
            ) : (
              <div inert className="space-y-8">
                <OrganizationSecuritySetting setting="login-method">
                  <LoginMethodCheckboxes
                    selection={selectionOf(
                      organization?.allowedLoginMethods ?? [],
                    )}
                    disabled
                  />
                  <SecuritySettingButtons />
                </OrganizationSecuritySetting>
                <OrganizationSecuritySetting setting="two-factor">
                  <TwoFactorSelect
                    choice={
                      organization
                        ? twoFactorChoiceOf(organization.is2FARequired)
                        : null
                    }
                    readOnly
                  />
                  <SecuritySettingButtons />
                </OrganizationSecuritySetting>
              </div>
            )}
          </CardContent>
        </Card>
      </Region>
      <Region name="audit-logs">
        <Card aria-hidden="true" data-testid="organization-audit-skeleton">
          <OrganizationAuditLogsCardHeader />
          <CardContent className="space-y-6">
            {readOnly ? (
              <OrganizationAuditNoPermission />
            ) : (
              <AuditLogExportFrame />
            )}
            <OrganizationAuditLogKeysSection
              action={
                <ReservedButton variant="outline" size="sm">
                  <Plus />
                  {t("organizations.auditKeysCreate")}
                </ReservedButton>
              }
            >
              {readOnly ? (
                <OrganizationKeysNoPermission />
              ) : (
                <OrganizationApiKeysFrame />
              )}
            </OrganizationAuditLogKeysSection>
          </CardContent>
        </Card>
      </Region>
    </>
  );
}

/**
 * An org route's pending frame: the page's header, then `children`; or, when
 * the org's login requirement is already known to refuse the caller
 * (w7/m466), nothing. The page that follows opens the requirement's dialog
 * once, rather than this frame opening it and the page opening it again.
 */
function OrganizationRouteSkeleton({
  section,
  children,
}: {
  section: OrganizationSection;
  children: (organizationId: string) => ReactNode;
}) {
  const params: { orgId?: string } = useParams({ strict: false });
  const organizationId = params.orgId ?? "";
  const block = useOrganizationLoginBlock(organizationId);
  return (
    <PageFrame
      pending={`organization-${section}`}
      header={
        <OrganizationPageHeader
          organizationId={organizationId}
          section={section}
          pending
        />
      }
    >
      {block ? null : children(organizationId)}
    </PageFrame>
  );
}

export function OrganizationWorkspacesRouteSkeleton() {
  return (
    <OrganizationRouteSkeleton section="workspaces">
      {(organizationId) => (
        <Region name="workspaces-table">
          <OrganizationWorkspacesCardSkeleton organizationId={organizationId} />
        </Region>
      )}
    </OrganizationRouteSkeleton>
  );
}

export function OrganizationMembersRouteSkeleton() {
  return (
    <OrganizationRouteSkeleton section="members">
      {(organizationId) => (
        <Region name="members-table">
          <OrganizationMembersCardSkeleton organizationId={organizationId} />
        </Region>
      )}
    </OrganizationRouteSkeleton>
  );
}

export function OrganizationSettingsRouteSkeleton() {
  return (
    <OrganizationRouteSkeleton section="settings">
      {(organizationId) => (
        <OrganizationSettingsSkeleton organizationId={organizationId} />
      )}
    </OrganizationRouteSkeleton>
  );
}

/**
 * Non-Owner view on `/organization/$orgId/new/workspace` (w3/157, ADR115 D4):
 * only Org Owners hold `createOrgWorkspace` (`can_create`). Shared by the
 * ready page and its pending frame (inert, reserved button) when the caller's
 * non-Owner role is already cached.
 */
export function OrganizationCreateWorkspaceForbidden({
  organizationId,
  pending = false,
}: {
  organizationId: string;
  pending?: boolean;
}) {
  const { t } = useTranslations();
  const content = (
    <PanelCenteredState
      icon={<Lock />}
      title={t("organizations.createOwnerOnlyTitle")}
      body={t("organizations.createOwnerOnlyBody")}
      action={
        pending ? (
          <ReservedButton variant="outline" size="sm">
            {t("organizations.backToWorkspaces")}
          </ReservedButton>
        ) : (
          <Button asChild variant="outline" size="sm">
            <Link
              to="/org/$orgId/workspaces"
              params={{ orgId: organizationId }}
            >
              {t("organizations.backToWorkspaces")}
            </Link>
          </Button>
        )
      }
    />
  );
  return (
    <Card
      aria-hidden={pending || undefined}
      data-testid={pending ? "organization-new-workspace-skeleton" : undefined}
    >
      <CardContent>
        {pending ? <div inert>{content}</div> : content}
      </CardContent>
    </Card>
  );
}

/**
 * `/organization/$orgId/new/workspace` body while the org loads (w3/157):
 * mirrors `OrganizationNewWorkspacePage`'s Workspace Details section (Name,
 * Organization, Privacy radio cards), org plan notice (ADR115 D2), and footer
 * actions; or the Owner-only card when a cached non-Owner role is already known.
 */
export function OrganizationNewWorkspaceFormSkeleton({
  organizationId,
}: {
  organizationId: string;
}) {
  const { t } = useTranslations();
  const { organization, role } = useSkeletonOrganization(organizationId);
  if (role !== null && role !== "OWNER") {
    return (
      <OrganizationCreateWorkspaceForbidden
        organizationId={organizationId}
        pending
      />
    );
  }
  const planKey = workspacePlanNameKey(organization?.plan ?? "scale");
  return (
    <div
      className="space-y-8"
      aria-hidden="true"
      data-testid="organization-new-workspace-skeleton"
    >
      <Region name="workspace-details" className="space-y-4">
        <h2 className="text-lg font-semibold">
          {t("workspaces.detailsTitle")}
        </h2>
        <div className="space-y-2">
          <Label>{t("organizations.fieldName")}</Label>
          <Skeleton className="h-9 w-full" />
        </div>
        <div className="space-y-2">
          <Label>{t("organizations.fieldOrganization")}</Label>
          <Skeleton className="h-9 w-full" />
        </div>
        <div className="space-y-2">
          <p className="text-sm font-medium">
            {t("organizations.fieldPrivacy")}
          </p>
          <div className="grid grid-cols-1 gap-2">
            {WORKSPACE_PRIVACY_OPTIONS.map((privacy) => (
              <WorkspacePrivacyOption
                key={privacy}
                privacy={privacy}
                checked={false}
                pending
                disabled
                tabIndex={-1}
              />
            ))}
          </div>
        </div>
      </Region>
      <Region name="organization-plan">
        <div className="rounded-md border bg-muted/40 p-3 text-sm">
          <p className="font-medium">{t("organizations.planIncluded")}</p>
          <p className="text-muted-foreground">
            <ReservedText>
              {t("organizations.planIncludedDetail", {
                plan: planKey ? t(planKey) : (organization?.plan ?? ""),
              })}
            </ReservedText>
          </p>
        </div>
      </Region>
      <Region name="actions" className="flex justify-end gap-2 border-t pt-4">
        <ReservedButton variant="outline">
          {t("organizations.cancel")}
        </ReservedButton>
        <ReservedButton variant="default">
          {t("organizations.createSubmit")}
        </ReservedButton>
      </Region>
    </div>
  );
}

/**
 * Route pending frame for `/organization/$orgId/new/workspace` (w3/157),
 * kept in this skeleton-only module so it stays out of the page's lazy chunk.
 */
export function OrganizationNewWorkspaceRouteSkeleton() {
  const { t } = useTranslations();
  const params: { orgId?: string } = useParams({ strict: false });
  const organizationId = params.orgId ?? "";
  const block = useOrganizationLoginBlock(organizationId);
  return (
    <PageFrame
      pending="organization-new-workspace"
      header={
        <PageHeader
          title={t("workspaces.createTitle")}
          description={t("organizations.createDescription")}
        />
      }
    >
      {block ? null : (
        <OrganizationNewWorkspaceFormSkeleton organizationId={organizationId} />
      )}
    </PageFrame>
  );
}

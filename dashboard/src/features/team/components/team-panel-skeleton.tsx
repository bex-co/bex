import { MoreHorizontal, Search, UserPlus } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableCell,
} from "@/common/components/ui/table";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Skeleton } from "@/common/components/ui/skeleton";
import { TableActionsHead } from "@/common/components/panel-states";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useOwnIdentity } from "@/features/team/hooks/use-own-identity";
import { isRole, type Role } from "@/features/team/types";

/** The caller's own role, as their row names it, from the capabilities'
 *  role once it is one of the team's roles. */
function ownRole(role: string | null): Role {
  return isRole(role) ? role : "ADMIN";
}

/**
 * The Team card's content while its members load: the search box, the table
 * header and one row shaped like the caller's own (the one member every
 * workspace has — "(you)", the identity id line, a role select and the row's
 * menu). A workspace with more members still grows by their rows on a first
 * visit; a revisit reads them from the cache instead.
 */
export function TeamMembersSkeleton({ canManage }: { canManage: boolean }) {
  const { t } = useTranslations();
  const { role } = useCapabilities();
  // The caller's email and identity id, transparent in MemberRow's classes,
  // so the row wraps as the loaded one does on a narrow screen (w9/082: the
  // bars this replaced drew a 174px card that loaded at 379px; w7/095).
  const own = useOwnIdentity();
  return (
    <div className="space-y-6" aria-hidden data-testid="team-members-skeleton">
      <div className="relative max-w-sm">
        <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          type="search"
          disabled
          tabIndex={-1}
          placeholder={t("team.searchPlaceholder")}
          className="pl-8"
        />
      </div>
      <Table>
        <TableHeader>
          <TableRow>
            <SortableTableHead label={t("team.colMember")} />
            <SortableTableHead label={t("team.colRole")} />
            <TableActionsHead />
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow data-skeleton-region="member-row">
            {/* TeamRowView's cells (w7/094): the member column takes what
                the role and action columns leave, the identity wraps its
                "(you)" with MemberIdentity's gaps, and the id line
                truncates. */}
            <TableCell className="w-full max-w-0">
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                {/* The member's 20 px avatar (w1/m648). */}
                <Skeleton className="size-5 shrink-0 rounded-full" />
                <span className="min-w-0 max-w-full break-words text-transparent">
                  {own.email}
                </span>
                <span className="shrink-0 text-transparent">
                  {t("team.youSuffix")}
                </span>
              </div>
              <div className="truncate font-mono text-xs text-transparent">
                {own.userId}
              </div>
            </TableCell>
            <TableCell>
              {/* An Admin's own role select is live, as on Render
                  (w10/m1106). A member reads their own role as text. */}
              {canManage ? (
                <Skeleton className="h-8 w-[7.5rem] @md:w-[150px]" />
              ) : (
                <span className="text-transparent">
                  {t(`team.role.${ownRole(role)}`)}
                </span>
              )}
            </TableCell>
            <TableCell className="text-right">
              {/* The caller's own row menu holds Leave workspace (w10/m1107),
                  whatever their role. */}
              <Button variant="ghost" size="icon" disabled tabIndex={-1}>
                <MoreHorizontal className="text-transparent" />
              </Button>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
  );
}

/**
 * The whole Team card before the workspace is known (the route and settings
 * skeletons): TeamPanel's static header — title, description and the Invite
 * button an admin sees — over TeamMembersSkeleton. A caller known not to
 * manage the workspace gets neither Invite nor the row's controls, as on the
 * ready card, whose description then takes the header's full width (w7/094).
 */
export function TeamPanelSkeleton({
  canManage = true,
}: {
  canManage?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <Card data-testid="team-panel-skeleton">
      <CardHeader>
        <CardTitle className="flex min-h-5 items-center gap-2">
          {t("team.title")}
        </CardTitle>
        <CardDescription>{t("team.description")}</CardDescription>
        {canManage ? (
          <CardAction aria-hidden>
            <Button variant="outline" size="sm" disabled tabIndex={-1}>
              <UserPlus /> {t("team.invite")}
            </Button>
          </CardAction>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-6">
        <TeamMembersSkeleton canManage={canManage} />
      </CardContent>
    </Card>
  );
}

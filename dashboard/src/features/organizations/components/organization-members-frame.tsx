import type { ReactNode } from "react";
import { AlertTriangle, Lock } from "lucide-react";
import {
  CardAction,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import {
  PanelCenteredState,
  TableActionsHead,
} from "@/common/components/panel-states";
import { TableHeader, TableRow } from "@/common/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs";
import { useTranslations } from "@/common/hooks/use-translations";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import type { SortState } from "@/features/projects/lib/resource-sort";
import type { MemberSortKey } from "@/features/organizations/lib/member-sort";
import { MEMBER_COLUMNS } from "@/features/organizations/types";

/** Every member row holds a small control's height, with or without one. */
export const MEMBER_ROW_CLASS = "h-12";

/** The Members card's static header, with the Owner's invite action. */
export function OrganizationMembersCardHeader({
  action,
}: {
  action?: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <CardHeader>
      <CardTitle>{t("organizations.membersCardTitle")}</CardTitle>
      <CardDescription>
        {t("organizations.membersCardDescription")}
      </CardDescription>
      {action ? <CardAction>{action}</CardAction> : null}
    </CardHeader>
  );
}

/** The Members card's two tabs, as Render's Members page has them. */
export type OrganizationMembersTab = "members" | "invites";

/**
 * Render's Members and Pending invites tabs over the card's tables (its
 * `Members-*` chunk, read 2026-12-14 for w10/m1108); Pending invites is
 * disabled while there are none. `children` are the tabs' panels.
 */
export function OrganizationMembersTabs({
  value,
  onValueChange,
  invitesDisabled,
  children,
}: {
  value: OrganizationMembersTab;
  onValueChange?: (value: OrganizationMembersTab) => void;
  invitesDisabled: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <Tabs
      value={value}
      onValueChange={(next) => onValueChange?.(next as OrganizationMembersTab)}
      className="gap-4"
    >
      <TabsList>
        <TabsTrigger value="members">
          {t("organizations.membersTab")}
        </TabsTrigger>
        <TabsTrigger value="invites" disabled={invitesDisabled}>
          {t("organizations.pendingTitle")}
        </TabsTrigger>
      </TabsList>
      {children}
    </Tabs>
  );
}

/** The Members tab's header row: Render's sortable Member email and
 *  Workspaces, then the row menu's head. */
export function OrganizationMembersTableHeader({
  sort,
  onSort,
}: {
  sort: SortState<MemberSortKey>;
  onSort: (key: MemberSortKey) => void;
}) {
  const { t } = useTranslations();
  return (
    <TableHeader>
      <TableRow>
        {MEMBER_COLUMNS.map((column) => (
          <SortableTableHead
            key={column.sort}
            label={t(column.label)}
            sortDirection={sort.key === column.sort ? sort.direction : null}
            onSort={() => onSort(column.sort)}
          />
        ))}
        <TableActionsHead />
      </TableRow>
    </TableHeader>
  );
}

/** A Guest's Members page: bex-api answers FORBIDDEN (ADR115 D4). */
export function OrganizationMembersForbidden() {
  const { t } = useTranslations();
  return (
    <PanelCenteredState
      icon={<Lock />}
      title={t("organizations.membersForbiddenTitle")}
      body={t("organizations.membersForbiddenBody")}
    />
  );
}

export function OrganizationMembersFailed() {
  const { t } = useTranslations();
  return (
    <PanelCenteredState
      icon={<AlertTriangle />}
      title={t("organizations.membersErrorTitle")}
      body={t("organizations.errorBody")}
    />
  );
}

import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { ChevronLeft } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
} from "@/common/components/ui/sidebar.tsx";
import { Skeleton } from "@/common/components/ui/skeleton";
import type { en } from "@/i18n";
import { SidebarBrand } from "./sidebar-brand";

/** Where a resource sidebar's back link goes, and what it reads. */
export interface ResourceSidebarBack {
  to: "/" | "/blueprints";
  labelKey: keyof typeof en;
}

const BACK_TO_DASHBOARD: ResourceSidebarBack = {
  to: "/",
  labelKey: "common.navBackToDashboard",
};

/**
 * The frame of a resource's own sidebar, a service's or a Postgres
 * database's (w1/m45, w3/m641): the logo and workspace switcher pinned on top,
 * a back link (the workspace overview, unless the resource's list is where
 * Render's goes, as a Blueprint's does, w3/m677), the resource's name, then
 * its navigation.
 */
export function ResourceSidebar({
  name,
  back = BACK_TO_DASHBOARD,
  children,
}: {
  /** The resource's title, or null while its read loads (draws a 20px skeleton
   *  line matching `<p className="text-sm">` so the nav below does not shift). */
  name: string | null;
  back?: ResourceSidebarBack;
  children: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarBrand />
      </SidebarHeader>
      <SidebarContent>
        <div className="flex flex-col gap-2 px-2 pt-2 pb-1 group-data-[collapsible=icon]:hidden">
          <Link
            to={back.to}
            className="relative flex items-center gap-1 text-xs font-medium text-muted-foreground after:absolute after:inset-x-0 after:-inset-y-1 after:content-[''] hover:text-foreground"
          >
            <ChevronLeft className="size-3.5" />
            {t(back.labelKey)}
          </Link>
          {name !== null ? (
            <p className="truncate text-sm font-semibold">{name}</p>
          ) : (
            <div
              aria-hidden="true"
              data-skeleton-region="resource-sidebar-title"
              className="flex h-5 items-center"
            >
              <Skeleton className="h-4 w-32 max-w-full" />
            </div>
          )}
        </div>
        {children}
      </SidebarContent>
    </Sidebar>
  );
}

import { useEffect, useRef } from "react";
import { useRouterState } from "@tanstack/react-router";
import {
  BookOpen,
  CircleHelp,
  LifeBuoy,
  Library,
  MessageSquare,
  Plug,
  Users,
} from "lucide-react";
import { Authenticated } from "@/common/components/authenticated";
import { UserNav } from "@/common/components/user-nav.tsx";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { SidebarTrigger, useSidebar } from "@/common/components/ui/sidebar.tsx";
import { useTranslations } from "@/common/hooks/use-translations";
import { supportMailto } from "@/common/lib/support";
import { MailtoLink } from "@/common/components/email-address";
import { cn } from "@/common/lib/utils/utils";
import { DocumentsMenuItem } from "@/features/documents/components/documents-menu-item";
import { DashboardBreadcrumbs } from "./dashboard-breadcrumbs";
import { GlobalSearch } from "./global-search";
import { NewResourceMenu } from "./new-resource-menu";

/** Phones: every top-bar control gets a 44px hit area without changing how it
 *  looks. */
const TOUCH_TARGETS =
  "max-md:[&_button]:relative max-md:[&_button]:min-w-10 max-md:[&_button]:after:absolute max-md:[&_button]:after:-inset-x-[3px] max-md:[&_button]:after:-inset-y-2 max-md:[&_button]:after:content-['']";

/**
 * Render-style global topbar. Its left side always answers “where am I?” and
 * its right side keeps workspace search and creation one click away. It lives
 * in DashboardLayout, so detail, settings, and creation routes all share the
 * same navigation instead of rendering an empty header.
 */
export function DashboardHeader() {
  const { isMobile, setOpenMobile } = useSidebar();
  // The shell persists across routes, so nothing unmounts the mobile drawer
  // when one of its links navigates: close it once a different destination
  // commits (w4/283). Mounting, a modified click that opens another tab and a
  // cancelled navigation leave the href, and so the drawer, alone.
  const href = useRouterState({ select: (state) => state.location.href });
  const shownHref = useRef(href);
  useEffect(() => {
    if (shownHref.current === href) return;
    shownHref.current = href;
    setOpenMobile(false);
  }, [href, setOpenMobile]);

  return (
    <header className="sticky top-0 z-50 shrink-0 border-b bg-background/95 backdrop-blur supports-backdrop-filter:bg-background/60">
      {/* It wraps below `lg` for a trail that takes a row of its own there
          (`Trail` in dashboard-breadcrumbs.tsx). */}
      <div className="flex min-w-0 items-center max-lg:flex-wrap">
        {/* Desktop always shows the icon rail (with its own toggle in the
            sidebar header, w2/m63), so this trigger is only needed on mobile,
            where the sidebar is an off-canvas Sheet. It stays while that Sheet
            covers it: closing the Sheet gives it the focus back. */}
        {isMobile ? (
          <div className={cn("shrink-0 pl-2 sm:pl-3", TOUCH_TARGETS)}>
            <SidebarTrigger />
          </div>
        ) : null}
        <DashboardBreadcrumbs />
        {/* With the header's border, 48px. */}
        <div
          className={cn(
            "ml-auto flex h-11.75 shrink-0 items-center gap-1.5 pr-3 sm:pr-4",
            TOUCH_TARGETS,
          )}
        >
          <GlobalSearch />
          <NewResourceMenu />
          <HelpMenu />
          <Authenticated>
            <UserNav />
          </Authenticated>
        </div>
      </div>
    </header>
  );
}

export function HelpMenu() {
  const { t } = useTranslations();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          size="icon-sm"
          className="hidden sm:inline-flex"
          aria-label={t("common.topbarHelp")}
        >
          <CircleHelp />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem asChild>
          <a href="https://bex.co/docs" target="_blank" rel="noreferrer">
            <Library />
            {t("common.topbarDocumentation")}
          </a>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <a
            href="https://bex.co/docs/platform/api-reference"
            target="_blank"
            rel="noreferrer"
          >
            <BookOpen />
            {t("common.topbarApiReference")}
          </a>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <a
            href="https://bex.co/docs/mcp-server"
            target="_blank"
            rel="noreferrer"
          >
            <Plug />
            {t("common.topbarMcpServer")}
          </a>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <a
            href="https://discord.gg/eWZvE4RSBw"
            target="_blank"
            rel="noreferrer"
          >
            <Users />
            {t("common.topbarCommunity")}
          </a>
        </DropdownMenuItem>
        <DropdownMenuItem asChild>
          <a
            href="https://github.com/bex-co/bex/issues/new"
            target="_blank"
            rel="noreferrer"
          >
            <MessageSquare />
            {t("common.topbarFeedback")}
          </a>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DocumentsMenuItem />
        <DropdownMenuItem asChild>
          <MailtoLink href={supportMailto()}>
            <LifeBuoy />
            {t("common.contactSupportSentence")}
          </MailtoLink>
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

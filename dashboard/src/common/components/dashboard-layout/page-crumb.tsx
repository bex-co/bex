import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import type { LucideIcon } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import type { SidebarNav } from "./sidebar-nav-groups";
import {
  BreadcrumbSeparator,
  CrumbMenu,
  SwitcherRow,
  type RenderLink,
} from "./switcher-items";

/** One of a resource's pages, as its sidebar or tab bar lists it. */
export interface ResourcePage {
  key: string;
  name: string;
  icon: LucideIcon;
  badge?: ReactNode;
  /** Whether it is the one on screen. */
  open: boolean;
  link: RenderLink;
}

/** What a resource's last crumb is drawn from. */
export interface PageCrumbProps {
  /** The resource, as the URL spells it. */
  id: string;
}

/**
 * The trail's last crumb, the open page of the resource, and Render's "Switch
 * page" menu of them all in the order its sidebar has (w3-routine/346). None
 * on a page the list does not hold, and no menu where it holds one page.
 */
export function PageCrumb({ pages }: { pages: ResourcePage[] }) {
  const { t } = useTranslations();
  // The page the menu was opened on. It closes as another page opens, which a
  // badge's own link does without choosing a row.
  const [menuOn, setMenuOn] = useState<string | null>(null);
  const open = pages.find((page) => page.open);
  if (menuOn !== null && menuOn !== open?.key) setMenuOn(null);
  if (!open) return null;
  const { icon: Icon, name } = open;
  return (
    <>
      <BreadcrumbSeparator />
      {pages.length > 1 ? (
        <CrumbMenu
          title={t("common.topbarSwitchPage")}
          name={name}
          icon={Icon}
          badge={open.badge}
          open={menuOn === open.key}
          onOpenChange={(opens) => setMenuOn(opens ? open.key : null)}
        >
          {pages.map((page) => (
            <SwitcherRow
              key={page.key}
              icon={page.icon}
              name={page.name}
              badge={page.badge}
              selected={page === open}
              link={page.link}
            />
          ))}
        </CrumbMenu>
      ) : (
        <span className="flex min-w-24 items-center gap-1 px-2.5 text-sm font-medium">
          <Icon aria-hidden="true" className="size-4 shrink-0" />
          <span className="truncate">{name}</span>
        </span>
      )}
    </>
  );
}

/** The last crumb of a resource whose sidebar or tabs draw `nav`; none while
 *  they draw no nav. */
export function NavPageCrumb({ nav }: { nav: SidebarNav | null }) {
  const { t } = useTranslations();
  if (!nav) return null;
  return (
    <PageCrumb
      pages={nav.groups
        .flatMap((group) => group.items)
        .map((item) => ({
          key: item.to,
          name: t(item.labelKey),
          icon: item.icon,
          badge: item.badge,
          open: nav.isItemActive(item.to),
          link: (props) => (
            <Link
              to={item.to}
              params={nav.linkParams}
              // The router would mark the resource's first page current under
              // every other one's path.
              activeOptions={{ exact: true }}
              {...props}
            />
          ),
        }))}
    />
  );
}

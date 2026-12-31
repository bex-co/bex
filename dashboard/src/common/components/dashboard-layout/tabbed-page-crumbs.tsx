import {
  buildSourcePages,
  isBuildSourcePageOpen,
} from "@/features/build-sources/lib/nav";
import { useBuildSource } from "@/features/build-sources/hooks/use-build-source";
import {
  isOrganizationPageOpen,
  ORGANIZATION_PAGES,
} from "@/features/organizations/lib/nav";
import { useWebhook } from "@/features/webhooks/hooks/use-webhook";
import { isWebhookPageOpen, WEBHOOK_PAGES } from "@/features/webhooks/lib/nav";
import { NavPageCrumb, type PageCrumbProps } from "./page-crumb";
import { useShownPathname } from "./resource-page-nav";

// The last crumb of what has its pages as tabs, under no sidebar of its own.
// Each reads what its page's own layout has read.

/** The top bar's last crumb on a webhook's pages. */
export function WebhookPageCrumb({ id }: PageCrumbProps) {
  const pathname = useShownPathname();
  const { endpoint } = useWebhook(id, { poll: false });
  return (
    <NavPageCrumb
      nav={
        endpoint && {
          groups: [{ items: WEBHOOK_PAGES }],
          linkParams: { webhookId: id },
          isItemActive: (to) => isWebhookPageOpen(pathname, id, to),
        }
      }
    />
  );
}

/** The top bar's last crumb on an organization's pages, which has nothing to
 *  read: the tabs are there for one that cannot be read too. */
export function OrganizationPageCrumb({ id }: PageCrumbProps) {
  const pathname = useShownPathname();
  return (
    <NavPageCrumb
      nav={{
        groups: [{ items: ORGANIZATION_PAGES }],
        linkParams: { orgId: id },
        isItemActive: (to) => isOrganizationPageOpen(pathname, id, to),
      }}
    />
  );
}

/** The top bar's last crumb on a Build Source's pages. */
export function BuildSourcePageCrumb({ id }: PageCrumbProps) {
  const pathname = useShownPathname();
  const { buildSource } = useBuildSource(id, { primed: true });
  return (
    <NavPageCrumb
      nav={
        buildSource && {
          groups: [{ items: buildSourcePages(buildSource.kind) }],
          linkParams: { buildSourceId: id },
          isItemActive: (to) => isBuildSourcePageOpen(pathname, id, to),
        }
      }
    />
  );
}

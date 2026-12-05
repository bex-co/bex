import type { ComponentProps, ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  ArrowRightLeft,
  Boxes,
  Layers,
  LockKeyhole,
  Plus,
  type LucideIcon,
} from "lucide-react";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { CREATE_TYPE_ITEMS } from "@/common/components/dashboard-layout/create-type-items";
import {
  environmentCreateLink,
  type EnvironmentCreateKind,
} from "@/features/environments/lib/environment-create-links";
import type { EnvironmentScope } from "@/features/environments/lib/environment-path";
import { GenerateBlueprintMenuItem } from "@/features/blueprints/components/generate-blueprint-menu-item";
import type { BlueprintExport } from "@/features/blueprints/lib/blueprint-export";
import { PlanPaywall } from "@/features/workspaces/components/plan-paywall";

/** bex's plans, Render's `/platform-features-by-plan`. */
const PLANS_URL = "https://bex.co/pricing";

interface NewMenuItem {
  kind: EnvironmentCreateKind;
  icon: LucideIcon;
  labelKey: string;
  beta?: boolean;
}

const SANDBOX_GROUP_ITEM: NewMenuItem = {
  kind: "sandbox-group",
  icon: Boxes,
  labelKey: "common.createTypeSandboxGroup",
  beta: true,
};

/**
 * The New menu's creates, in Render's order: Static Site, Web Service and
 * Private Service, Sandbox Group (Beta), Background Worker and Cron Job,
 * Postgres and Key Value, then Env Group, all under one "Create new" header.
 * Render's Workflow sits after Private Service; workflows are a non-goal.
 */
const ENVIRONMENT_NEW_MENU_ITEMS: NewMenuItem[] = [
  ...CREATE_TYPE_ITEMS.flatMap(({ id, icon, labelKey }) => {
    const item = { kind: id, icon, labelKey };
    return id === "private_service" ? [item, SANDBOX_GROUP_ITEM] : [item];
  }),
  { kind: "env-group", icon: Layers, labelKey: "environments.newMenuEnvGroup" },
];

/**
 * An environment section's New menu, Render's (w1/m684): the full-width New
 * row under the section's resource table opens it. Each create opens its page
 * at Render's URL inside this environment, so the project and environment
 * are chosen; Move existing services follows, then Generate Blueprint
 * (w3/m681) while the environment has a service, Postgres or Key Value.
 *
 * In a protected environment a non-Admin sees the create and move items
 * disabled with Render's protected icon, and the reason under the header; at
 * the plan's services per workspace the row carries the limit and opens
 * Render's paywall instead of the menu.
 */
export function EnvironmentNewMenu({
  scope,
  restrictedReason,
  serviceCount,
  serviceLimit,
  blueprintExport,
  onMove,
}: {
  scope: EnvironmentScope;
  /** Why a non-Admin may not place a resource here (protected), if so. */
  restrictedReason?: string;
  serviceCount: number;
  /** The plan's services per workspace; `null` when unlimited. */
  serviceLimit: number | null;
  /** What Generate Blueprint opens with: the environment's services,
   *  Postgres and Key Value, named for its project and environment. */
  blueprintExport: Omit<BlueprintExport, "source">;
  onMove: () => void;
}) {
  const { t } = useTranslations();
  const restricted = restrictedReason !== undefined;
  const label = (
    <>
      <Plus />
      {t("environments.newMenuTrigger")}
    </>
  );
  if (serviceLimit !== null && serviceCount >= serviceLimit) {
    return (
      <PlanPaywall
        align="start"
        trigger={
          <NewRowButton>
            {label}
            <span className="tabular-nums text-muted-foreground">
              {serviceLimit}/{serviceLimit}
            </span>
          </NewRowButton>
        }
        title={t("environments.serviceLimitTitle")}
        body={t("environments.serviceLimitBody")}
        learnMoreHref={PLANS_URL}
      />
    );
  }
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <NewRowButton>{label}</NewRowButton>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="start"
        className="max-h-[calc(100vh-200px)] w-64 overflow-y-auto"
      >
        <DropdownMenuLabel>
          {t("environments.newMenuCreateNew")}
        </DropdownMenuLabel>
        {restricted ? (
          <p className="px-2 pb-1.5 text-xs text-muted-foreground">
            {restrictedReason}
          </p>
        ) : null}
        {ENVIRONMENT_NEW_MENU_ITEMS.map(
          ({ kind, icon: Icon, labelKey, beta }) =>
            restricted ? (
              <DropdownMenuItem key={kind} disabled>
                <LockKeyhole />
                {t(labelKey)}
                {beta ? <BetaBadge /> : null}
              </DropdownMenuItem>
            ) : (
              <DropdownMenuItem key={kind} asChild>
                <Link {...environmentCreateLink(kind, scope)}>
                  <Icon />
                  {t(labelKey)}
                  {beta ? <BetaBadge /> : null}
                </Link>
              </DropdownMenuItem>
            ),
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={restricted} onSelect={onMove}>
          {restricted ? <LockKeyhole /> : <ArrowRightLeft />}
          {t("environments.moveExistingServices")}
        </DropdownMenuItem>
        {blueprintExport.resources.length > 0 ? (
          <GenerateBlueprintMenuItem
            handed={{ ...blueprintExport, source: "project environment menu" }}
          />
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/** Render's trailing New row: full width, left-aligned, under the table. The
 *  menu or popover trigger it is drawn as may pass a class of its own, which
 *  joins the row's rather than replacing it. Its label starts 12 px in, the
 *  ghost button's own inset for a label led by an icon, as the page's frame
 *  draws it (w1/190). */
function NewRowButton({
  className,
  children,
  ...props
}: ComponentProps<typeof Button> & { children: ReactNode }) {
  return (
    <Button
      variant="ghost"
      {...props}
      className={cn(
        "h-12 w-full justify-start rounded-none border-t px-3 font-normal",
        className,
      )}
    >
      {children}
    </Button>
  );
}

function BetaBadge() {
  const { t } = useTranslations();
  return (
    <Badge variant="secondary" className="ml-auto">
      {t("common.betaBadge")}
    </Badge>
  );
}

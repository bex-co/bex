import { Layers, Pencil, Plus, Trash2 } from "lucide-react";
import { RuleRowSkeleton } from "@/common/components/ip-allow-list-editor";
import { IPAllowListProxiedNotice } from "@/common/components/ip-allow-list-proxied-notice";
import { InboundIPLevelsSkeleton } from "@/common/components/inbound-ip-levels-skeleton";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { buttonVariants } from "@/common/components/ui/button";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import {
  ALLOW_ALL_PAIR_ENTRIES,
  isAllowAllRule,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import type { CachedEnvironment } from "@/features/environments/hooks/use-cached-environment";
import type { EnvironmentSettingsAccess } from "@/features/environments/hooks/use-environment-settings-access";
import type { EnvironmentSettingsSection } from "@/features/environments/lib/settings";
import {
  CHOICE_RADIO_CLASS,
  ChoiceCardBody,
  ChoiceOptionRow,
  LastEnvironmentNotice,
  NoEnvGroupsLine,
  PlanGateRow,
} from "@/features/environments/components/environment-settings-layout";
import {
  CONNECTION_OPTIONS,
  PROTECTION_OPTIONS,
  type ChoiceOptionCopy,
} from "@/features/environments/lib/settings";

const INPUT_BAR = cn("h-9 w-full", TOUCH_TARGET_HEIGHT);

/**
 * The Environment Groups card's table while its env groups load, both in the
 * card and in the page's pending frame: the ready table's own header and one
 * row (an env group's name over its id) per env group the environment holds.
 */
export function EnvGroupsTableSkeleton({ rows }: { rows: number }) {
  return (
    <div aria-hidden="true" data-skeleton-region="env-groups-table">
      <Table>
        <TableHeader>
          <TableRow className="hover:bg-transparent">
            <TableHead>
              <Skeleton className="h-3 w-16" />
            </TableHead>
            <TableHead>
              <Skeleton className="ml-auto h-3 w-24" />
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {Array.from({ length: rows }, (_, index) => (
            <TableRow key={index} className="hover:bg-transparent">
              <TableCell>
                <Skeleton className="h-5 w-32" />
                <Skeleton className="h-4 w-48" />
              </TableCell>
              <TableCell>
                <Skeleton className="ml-auto h-4 w-16" />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

function TitleBar({ children }: { children: string }) {
  return (
    <CardTitle className="relative w-fit">
      <ReservedText>{children}</ReservedText>
    </CardTitle>
  );
}

function DescriptionBar({ children }: { children: string }) {
  return (
    <CardDescription className="relative">
      <ReservedText>{children}</ReservedText>
    </CardDescription>
  );
}

function EditBar({ variant }: { variant: "outline" | "ghost" }) {
  const { t } = useTranslations();
  return (
    <ReservedButton variant={variant} size="sm" className={TOUCH_TARGET_HEIGHT}>
      <Pencil />
      {t("environments.settingsEdit")}
    </ReservedButton>
  );
}

/** A Permissions or Connections card in read mode: both options, unchosen. */
function ChoiceCardSkeleton({
  title,
  paragraphs,
  options,
  gate,
}: {
  title: string;
  paragraphs: string[];
  options: Array<ChoiceOptionCopy<string>>;
  /** The plan gate's sentence and button, below Pro. */
  gate?: { text: string; button: string };
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <TitleBar>{title}</TitleBar>
      </CardHeader>
      <CardContent className="space-y-4">
        <ChoiceCardBody
          explanation={paragraphs.map((text) => (
            <p key={text} className="relative">
              <ReservedText>{text}</ReservedText>
            </p>
          ))}
          choice={
            <div className="space-y-2">
              {options.map((option) => (
                <ChoiceOptionRow
                  key={option.value}
                  radio={
                    <Skeleton
                      className={cn(CHOICE_RADIO_CLASS, "rounded-full")}
                    />
                  }
                  title={<ReservedText>{t(option.titleKey)}</ReservedText>}
                  icon={option.icon}
                  hint={<ReservedText>{t(option.hintKey)}</ReservedText>}
                />
              ))}
            </div>
          }
          actions={gate ? null : <EditBar variant="ghost" />}
        />
        {gate ? (
          <PlanGateRow
            text={<ReservedText>{gate.text}</ReservedText>}
            action={
              <ReservedButton
                variant="default"
                size="sm"
                className={TOUCH_TARGET_HEIGHT}
              >
                {gate.button}
              </ReservedButton>
            }
          />
        ) : null}
      </CardContent>
    </Card>
  );
}

/** The Networking card's rules on Scale: a row each, or the blocked line. */
function RuleRowsSkeleton({ rules }: { rules: number }) {
  const { t } = useTranslations();
  return rules === 0 ? (
    <span className="relative text-sm">
      <ReservedText>{t("environments.ipAllowListOpen")}</ReservedText>
    </span>
  ) : (
    <div className="space-y-2" data-preview="ip-rule-rows">
      {Array.from({ length: rules }, (_, index) => (
        <RuleRowSkeleton key={index} touch />
      ))}
    </div>
  );
}

/**
 * The Networking card's rules below Scale: the open line while they allow
 * all, else what is still enforced (its rules, or the blocked line) with the
 * reset.
 */
function LockedRulesSkeleton({ rules }: { rules: IPAllowListEntryDraft[] }) {
  const { t } = useTranslations();
  if (isAllowAllRule(rules)) {
    return (
      // The ready line is a bare span, so it sits in a line box at the card's
      // own 24px line height.
      <div>
        <span className="relative text-sm">
          <ReservedText>{t("environments.ipAllowListAllowsAll")}</ReservedText>
        </span>
      </div>
    );
  }
  const reset = (
    <ReservedButton variant="outline" size="sm" className={TOUCH_TARGET_HEIGHT}>
      <Plus />
      {t("environments.ipAllowListResetAllowAll")}
    </ReservedButton>
  );
  return rules.length === 0 ? (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
      <span className="relative text-sm">
        <ReservedText>{t("environments.ipAllowListOpen")}</ReservedText>
      </span>
      {reset}
    </div>
  ) : (
    <>
      <div className="space-y-1">
        {rules.map((rule) => (
          <Skeleton key={rule.cidrBlock} className="h-5 w-48 max-w-full" />
        ))}
      </div>
      {reset}
    </>
  );
}

/**
 * The environment settings page's cards while the environment loads
 * (w1/m683), each at its ready card's geometry in read mode. The role and the
 * plan decide the sections and gates (`useEnvironmentSettingsAccess`, as on
 * the page). `known` is the environment as the cache already has it, as it
 * does when the page is opened from its project: it decides the parts that
 * depend on the environment, which are its env groups (a row each, or the
 * line for none), its inbound IP rules and their proxied-domain notice, and
 * the notice on a project's only environment. Unknown, it is drawn as a new
 * one beside another: no env groups, the seeded allow-all pair and no notice.
 * Static copy is reserved with its own translated text; no value of the
 * environment's is shown.
 */
export function EnvironmentSettingsCardsSkeleton({
  access: {
    sections,
    permissionsGated,
    connectionsGated,
    belowScale,
    deleteReason,
  },
  known,
}: {
  access: EnvironmentSettingsAccess;
  known: CachedEnvironment | null;
}) {
  const { t } = useTranslations();
  const envGroups = known?.environment.envGroupIds.length ?? 0;
  const rules = known?.environment.ipAllowListEntries ?? ALLOW_ALL_PAIR_ENTRIES;
  const proxiedDomains = known?.environment.ipAllowListProxiedDomains ?? [];
  const [beforeProject, afterProject] = aroundPlaceholder(
    t("environments.deleteLastEnvironment", { project: PLACEHOLDER_SENTINEL }),
  );
  const cards: Record<EnvironmentSettingsSection, React.ReactNode> = {
    name: (
      <Card>
        <CardHeader>
          <TitleBar>{t("environments.nameCardTitle")}</TitleBar>
          <DescriptionBar>
            {t("environments.nameCardDescription")}
          </DescriptionBar>
          <CardAction>
            <EditBar variant="outline" />
          </CardAction>
        </CardHeader>
        <CardContent className="space-y-2">
          <Skeleton className={cn(INPUT_BAR, "max-w-[35rem]")} />
        </CardContent>
      </Card>
    ),
    permissions: (
      <ChoiceCardSkeleton
        title={t("environments.permissionsCardTitle")}
        paragraphs={[
          t("environments.permissionsDefaultBody"),
          t("environments.permissionsProtectedBody", {
            protectedEnvironment: t("environments.permissionsProtectedLink"),
          }),
        ]}
        options={PROTECTION_OPTIONS}
        gate={
          permissionsGated
            ? {
                text: t("environments.permissionsPaywall", {
                  plan: t("workspaces.planProName"),
                }),
                button: t("environments.upgrade"),
              }
            : undefined
        }
      />
    ),
    "cross-environment-connections": (
      <ChoiceCardSkeleton
        title={t("environments.connectionsCardTitle")}
        paragraphs={[
          t("environments.connectionsBody"),
          t("environments.connectionsBodyOutside"),
        ]}
        options={CONNECTION_OPTIONS}
        gate={
          connectionsGated
            ? {
                text: t("environments.connectionsPaywall", {
                  plan: t("workspaces.planProName"),
                }),
                button: t("environments.upgrade"),
              }
            : undefined
        }
      />
    ),
    "environment-groups": (
      <Card>
        <CardHeader>
          <TitleBar>{t("environments.envGroupsCardTitle")}</TitleBar>
          <CardAction>
            <ReservedButton
              variant="outline"
              size="sm"
              className={TOUCH_TARGET_HEIGHT}
            >
              <Layers />
              {t("environments.envGroupsNew")}
            </ReservedButton>
          </CardAction>
        </CardHeader>
        <CardContent className="space-y-4">
          <Skeleton className={INPUT_BAR} />
          {envGroups === 0 ? (
            <NoEnvGroupsLine>
              <ReservedText>{t("environments.envGroupsNone")}</ReservedText>
            </NoEnvGroupsLine>
          ) : (
            <EnvGroupsTableSkeleton rows={envGroups} />
          )}
        </CardContent>
      </Card>
    ),
    networking: (
      <Card>
        <CardHeader>
          <TitleBar>{t("environments.networkingCardTitle")}</TitleBar>
          <DescriptionBar>{t("environments.ipAllowListLabel")}</DescriptionBar>
        </CardHeader>
        <CardContent className="space-y-4">
          {proxiedDomains.length > 0 ? (
            <div
              className="relative"
              data-skeleton-region="ip-allow-list-proxied-notice"
            >
              <div className="invisible">
                <IPAllowListProxiedNotice domains={proxiedDomains} />
              </div>
              <SkeletonSpan />
            </div>
          ) : null}
          {/* The workspace's rules, which also apply (w4/m710). */}
          <InboundIPLevelsSkeleton
            environment={false}
            ownType={t("common.inboundIpLevelEnvironment")}
          />
          {belowScale ? (
            <div className="space-y-2">
              <p className="relative text-xs">
                <ReservedText>
                  {t("environments.ipAllowListScalePlanOnly")}
                </ReservedText>{" "}
                {/* The ready Upgrade link is a button: 44px tall on a touch
                    layout, which sets its line's height. */}
                <span
                  data-touch-spacer=""
                  className={cn(
                    buttonVariants({ variant: "link" }),
                    "invisible h-auto p-0 text-xs",
                  )}
                >
                  {t("environments.upgrade")}
                </span>
              </p>
              <LockedRulesSkeleton rules={rules} />
            </div>
          ) : (
            <div className="space-y-2">
              <p className="relative text-xs">
                <ReservedText>{t("environments.ipAllowListHint")}</ReservedText>
              </p>
              <RuleRowsSkeleton rules={rules.length} />
              <div className="flex flex-wrap gap-2">
                <Skeleton className={cn(INPUT_BAR, "max-w-xs min-w-0")} />
                <Skeleton className={cn(INPUT_BAR, "max-w-xs min-w-0")} />
                <ReservedButton
                  variant="outline"
                  size="sm"
                  className={TOUCH_TARGET_HEIGHT}
                >
                  <Layers className="invisible" />
                  {t("environments.ipAllowListAdd")}
                </ReservedButton>
                <ReservedButton
                  variant="outline"
                  size="sm"
                  className={TOUCH_TARGET_HEIGHT}
                >
                  {t("environments.cancel")}
                </ReservedButton>
                <ReservedButton
                  variant="default"
                  size="sm"
                  className={TOUCH_TARGET_HEIGHT}
                >
                  {t("environments.settingsCardSave")}
                </ReservedButton>
              </div>
            </div>
          )}
        </CardContent>
      </Card>
    ),
    "delete-environment": deleteReason ? (
      <Card>
        <CardHeader>
          <TitleBar>{t("environments.deleteCardDenied")}</TitleBar>
          <DescriptionBar>{deleteReason}</DescriptionBar>
        </CardHeader>
      </Card>
    ) : (
      <Card className="border-destructive/50">
        <CardHeader>
          <TitleBar>{t("environments.deleteCardTitle")}</TitleBar>
          <DescriptionBar>
            {t("environments.deleteCardDescription")}
          </DescriptionBar>
        </CardHeader>
        <CardContent className="space-y-6">
          {known?.onlyEnvironment ? (
            <LastEnvironmentNotice>
              <ReservedText>
                {beforeProject}
                <span className="font-medium">
                  {t("environments.deleteLastEnvironmentProject")}
                </span>
                {afterProject}
              </ReservedText>
            </LastEnvironmentNotice>
          ) : null}
          <ReservedButton variant="destructive" className={TOUCH_TARGET_HEIGHT}>
            <Trash2 />
            {t("environments.deleteButton")}
          </ReservedButton>
        </CardContent>
      </Card>
    ),
  };
  return (
    <>
      {sections.map((section) => (
        <section
          key={section}
          data-skeleton-region={section}
          className={SECTION_NAVIGATION_TARGET_CLASS}
        >
          {cards[section]}
        </section>
      ))}
    </>
  );
}

import { ChevronDown, Link2, Link2Off } from "lucide-react";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import {
  defaultDeployChoice,
  deployChoices,
} from "@/features/services/lib/deploy-choices";

/**
 * The Environment Groups card's two lists, "Linked (n)" then "Available to
 * link", each a heading over a bordered list of groups. The ready card and its
 * loading frame share these classes so the two stay one shape (w1/210).
 */
export const ENV_GROUPS_LISTS_CLASS = "space-y-6";
export const ENV_GROUPS_SECTION_CLASS = "space-y-2";
export const ENV_GROUP_LIST_CLASS = "divide-y rounded-md border px-4";
/** A group's row: its name beside its Link or Unlink, its keys under both. */
export const ENV_GROUP_ROW_CLASS =
  "grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-3 gap-y-2 py-4";
/** A service's row: the name and its Linked badge, wrapping before the
 *  control does. */
export const ENV_GROUP_NAME_CLASS =
  "col-start-1 row-start-1 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 self-center";
export const ENV_GROUP_ACTION_CLASS =
  "col-start-2 row-start-1 flex shrink-0 items-center gap-1";
/** A build source's row: the name and its Linked badge over the keys, beside
 *  the control. */
export const BUILD_SOURCE_GROUP_DETAILS_CLASS = "min-w-0 space-y-2";
export const BUILD_SOURCE_GROUP_NAME_CLASS =
  "flex flex-wrap items-center gap-2";

/**
 * A group's name as it loads: a representative 17-character name laid out
 * invisibly in the ready name's type, so the Linked badge beside it wraps as
 * it does for a group of that length in this language and at this width.
 */
const REPRESENTATIVE_GROUP_NAME = "shared-production";
/** One key badge's bar: a badge is 22 px (12 px type, padding and border). */
const KEYS_BAR_CLASS = "h-[22px] w-28 max-w-full";

type EnvGroupsRows = "service" | "buildSource";

/** The Linked badge, at its translated width. */
function LinkedBadge() {
  const { t } = useTranslations();
  return (
    <ReservedBadge variant="secondary">
      {t("services.envGroupLinked")}
    </ReservedBadge>
  );
}

/**
 * One group's row as it loads, in the ready row's geometry: a service's
 * `EnvGroupItem` or a build source's `BuildSourceEnvGroupRow`, linked (with
 * its badge and Unlink) or to link.
 */
function EnvGroupRowSkeleton({
  rows,
  linked,
}: {
  rows: EnvGroupsRows;
  linked: boolean;
}) {
  const { t } = useTranslations();
  if (rows === "service") {
    return (
      <div data-env-group-row-skeleton="" className={ENV_GROUP_ROW_CLASS}>
        <div className={ENV_GROUP_NAME_CLASS}>
          {/* The name's link: 24 px, and a 44 px target by the touch rule. */}
          <span className="flex min-h-6 min-w-0 items-center max-lg:min-h-11 pointer-coarse:min-h-11">
            <span className="relative text-sm font-medium whitespace-nowrap">
              <ReservedText>{REPRESENTATIVE_GROUP_NAME}</ReservedText>
            </span>
          </span>
          {linked ? <LinkedBadge /> : null}
        </div>
        <div className={ENV_GROUP_ACTION_CLASS}>
          {linked ? (
            <ReservedButton
              variant="outline"
              size="sm"
              className={TOUCH_TARGET_HEIGHT}
            >
              <Link2Off />
              {t("services.envGroupUnlink")}
            </ReservedButton>
          ) : (
            // The Link control's face depends on the service; the row keeps
            // one line whatever its width.
            <Skeleton className={cn("h-8 w-24", TOUCH_TARGET_HEIGHT)} />
          )}
        </div>
        <Skeleton className={cn("col-span-2", KEYS_BAR_CLASS)} />
      </div>
    );
  }
  // A build source's Link control starts on "Link only" (w4/m740).
  const target = { kind: "buildSource" } as const;
  const choices = deployChoices(target, "link");
  const faceKey =
    choices.find((choice) => choice.id === defaultDeployChoice(target, choices))
      ?.labelKey ?? "services.envGroupLink";
  return (
    <div data-env-group-row-skeleton="" className={ENV_GROUP_ROW_CLASS}>
      <div className={BUILD_SOURCE_GROUP_DETAILS_CLASS}>
        <div className={BUILD_SOURCE_GROUP_NAME_CLASS}>
          <span className="relative font-medium break-all">
            <ReservedText>{REPRESENTATIVE_GROUP_NAME}</ReservedText>
          </span>
          {linked ? <LinkedBadge /> : null}
        </div>
        <Skeleton className={KEYS_BAR_CLASS} />
      </div>
      {linked ? (
        <ReservedButton variant="outline" size="sm">
          <Link2Off />
          {t("services.envGroupUnlink")}
        </ReservedButton>
      ) : (
        <div className="flex">
          <ReservedButton variant="outline" size="sm">
            <Link2 />
            {t(faceKey)}
          </ReservedButton>
          <ReservedButton
            variant="outline"
            size="sm"
            className="border-l-0 px-2"
          >
            <ChevronDown />
          </ReservedButton>
        </div>
      )}
    </div>
  );
}

/**
 * The Environment Groups card's lists while the workspace's groups load: one
 * linked group and one to link, the representative counts. A service's
 * Environment tab draws it in its route frame and in the card itself, and a
 * build source's in its Build-time card and that tab's frame, so the frame and
 * the card cannot drift (w1/210). A group whose key the service overrides adds
 * its note, and each group past one its row, when the groups arrive.
 */
export function EnvGroupsListSkeleton({
  rows = "service",
}: {
  rows?: EnvGroupsRows;
}) {
  return (
    <div
      data-env-groups-skeleton={rows}
      className={ENV_GROUPS_LISTS_CLASS}
      aria-hidden="true"
    >
      {/* "Linked (1)" and "Available to link (1)": 14 px headings. */}
      {[
        { linked: true, heading: "w-20" },
        { linked: false, heading: "w-36" },
      ].map(({ linked, heading }) => (
        <div key={heading} className={ENV_GROUPS_SECTION_CLASS}>
          <Skeleton className={cn("h-5", heading)} />
          <div className={ENV_GROUP_LIST_CLASS}>
            <EnvGroupRowSkeleton rows={rows} linked={linked} />
          </div>
        </div>
      ))}
    </div>
  );
}

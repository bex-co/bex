import { ChevronDown, Link2, Link2Off } from "lucide-react";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { buttonVariants } from "@/common/components/ui/button";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  TOUCH_TARGET_HEIGHT,
  TOUCH_TARGET_MIN_HEIGHT,
} from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import {
  LINK_CHOICE_FACE_CLASS,
  LINK_CHOICE_FACE_SIZE_CLASS,
  LINK_CHOICE_LABEL_CLASS,
  LINK_CHOICE_TRIGGER_CLASS,
} from "@/features/env-groups/lib/link-choice-classes";
import {
  defaultDeployChoice,
  deployChoices,
  type DeployChoiceTarget,
} from "@/features/services/lib/deploy-choices";

/**
 * The Environment Groups card's two lists, "Linked (n)" then "Available to
 * link", each a heading over a bordered list of groups. The ready card and its
 * loading frame share these classes so the two stay one shape (w1/210).
 */
export const ENV_GROUPS_LISTS_CLASS = "space-y-6";
export const ENV_GROUPS_SECTION_CLASS = "space-y-2";
export const ENV_GROUP_LIST_CLASS = "divide-y rounded-md border px-4";
/**
 * A group's row: its name beside its Link or Unlink, its keys under both. The
 * control takes at most two thirds of the row, so on a phone a long Link face
 * wraps beside the name instead of pushing the page sideways (w1/213).
 */
export const ENV_GROUP_ROW_CLASS =
  "grid grid-cols-[minmax(0,1fr)_fit-content(66%)] items-start gap-x-3 gap-y-2 py-4";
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
 * The service a loading row's Link control is drawn for: one built from its
 * own repository with Auto-Deploy on, Render's default for a Git-backed
 * service, whose Link starts on "Link, rebuild, and deploy" (w4/m740).
 */
const REPRESENTATIVE_SERVICE: DeployChoiceTarget = {
  kind: "service",
  type: "web_service",
  repo: "repository",
  autoDeploy: true,
};

/**
 * A group's Link control as it loads: the split button's face, with the words
 * target's Link starts on laid out invisibly in the ready face's classes, so
 * they wrap where the ready ones do (w1/213), and its menu button. A
 * service's rows add the touch rule's floor, which its ready buttons take.
 */
function ReservedLinkControl({
  target,
  touch = false,
}: {
  target: DeployChoiceTarget;
  touch?: boolean;
}) {
  const { t } = useTranslations();
  const choices = deployChoices(target, "link");
  const faceKey =
    choices.find((choice) => choice.id === defaultDeployChoice(target, choices))
      ?.labelKey ?? "services.envGroupLink";
  const floor = touch ? TOUCH_TARGET_MIN_HEIGHT : undefined;
  return (
    <div className="flex">
      <span className="relative flex min-w-0 flex-1">
        <span
          className={cn(
            buttonVariants({ variant: "outline", size: "sm" }),
            LINK_CHOICE_FACE_CLASS,
            LINK_CHOICE_FACE_SIZE_CLASS.sm,
            floor,
            "invisible",
          )}
        >
          <Link2 />
          <span className={LINK_CHOICE_LABEL_CLASS}>{t(faceKey)}</span>
        </span>
        <SkeletonSpan />
      </span>
      <ReservedButton
        variant="outline"
        size="sm"
        className={cn(LINK_CHOICE_TRIGGER_CLASS, "border-l-0", floor)}
      >
        <ChevronDown />
      </ReservedButton>
    </div>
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
          <span
            className={cn(
              "flex min-h-6 min-w-0 items-center",
              TOUCH_TARGET_MIN_HEIGHT,
            )}
          >
            <span className="relative text-sm font-medium break-all">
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
            <ReservedLinkControl target={REPRESENTATIVE_SERVICE} touch />
          )}
        </div>
        <Skeleton className={cn("col-span-2", KEYS_BAR_CLASS)} />
      </div>
    );
  }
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
        // A build source's Link control starts on "Link only" (w4/m740).
        <ReservedLinkControl target={{ kind: "buildSource" }} />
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

import { CircleCheck, TriangleAlert } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
} from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { LOGIN_REQUIREMENT_SETTINGS } from "@/features/workspaces/lib/login-requirements";

/** The notice's box, the same in the ready card and its placeholder. */
const NOTICE_CLASS =
  "flex items-center gap-3 rounded-lg border px-4 py-3 text-sm";

/**
 * Render's notice: a warning naming how many members do not meet the
 * requirement, in bold, with "View members"; or, with `count` 0, the success
 * line naming "All members". `pending` draws the same box, words and button
 * without ink, for a count the page does not know yet (0 unless told):
 * once the read answers, the box holds the shape it will have.
 */
export function LoginRequirementNotice({
  requirement,
  count = 0,
  pending = false,
  onViewMembers,
}: {
  requirement: WorkspaceLoginRequirement;
  count?: number;
  pending?: boolean;
  onViewMembers?: () => void;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const missing = count > 0;
  const [before, after] = aroundPlaceholder(
    missing
      ? t(setting.noticeKey, { count, members: PLACEHOLDER_SENTINEL })
      : t(setting.allCompliantKey, { members: PLACEHOLDER_SENTINEL }),
  );
  const sentence = (
    <>
      {before}
      <strong className="font-semibold">
        {missing
          ? t("workspaces.loginNoticeMembers", { count })
          : t("workspaces.loginNoticeAllMembers")}
      </strong>
      {after}
    </>
  );
  const view = t("workspaces.loginNoticeViewMembers", { count });
  const Icon = missing ? TriangleAlert : CircleCheck;
  return (
    <div
      role={pending ? undefined : "status"}
      aria-hidden={pending || undefined}
      data-login-requirement-notice={
        pending ? "pending" : missing ? "missing" : "all"
      }
      data-skeleton-region={pending ? `${setting.section}-notice` : undefined}
      className={cn(
        NOTICE_CLASS,
        missing
          ? "border-amber-500/40 bg-amber-500/10"
          : "border-emerald-500/40 bg-emerald-500/10",
      )}
    >
      <Icon
        aria-hidden="true"
        className={cn(
          "size-4 shrink-0",
          pending && "invisible",
          missing
            ? "text-amber-600 dark:text-amber-400"
            : "text-emerald-600 dark:text-emerald-400",
        )}
      />
      <div className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="relative min-w-0 flex-[1_1_16rem]">
          {pending ? <ReservedText>{sentence}</ReservedText> : sentence}
        </p>
        {missing ? (
          pending ? (
            <ReservedButton variant="outline" size="sm">
              {view}
            </ReservedButton>
          ) : (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={onViewMembers}
            >
              {view}
            </Button>
          )
        ) : null}
      </div>
    </div>
  );
}

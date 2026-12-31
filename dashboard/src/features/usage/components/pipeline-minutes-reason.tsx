import { Link } from "@tanstack/react-router";
import { useTranslations } from "@/common/hooks/use-translations";
import { SLOT } from "@/common/lib/translation-slot";

/** bex's page on what stops when a workspace's usage runs out, its pipeline
 *  minutes included, which the notice's Learn more opens where Render's opens
 *  Render's own (w3-routine/363). */
export const PIPELINE_MINUTES_DOCS_URL =
  "https://bex.co/docs/platform/free-and-plan-limits#usage-runs-out";

const LINK_CLASS = "underline underline-offset-2";

/**
 * Why Manual Build and Manual Deploy are disabled while the workspace's
 * pipeline minutes are spent (w3/108), in Render's words: "You’ve used up the
 * maximum number of pipeline minutes specified by your spend limit." with
 * "pipeline minutes" linking Workspace Settings → Build Pipeline, then "Learn
 * more." on its own line (Render's `Fk`).
 */
export function PipelineMinutesReason() {
  const { t } = useTranslations();
  // Every language names {minutes} before {learnMore}.
  const [before, between = "", after = ""] = t(
    "usage.pipelineMinutesExceeded",
    { minutes: SLOT, learnMore: SLOT },
  ).split(SLOT);
  return (
    <span className="block max-w-64 space-y-1 text-left">
      <span className="block">
        {before}
        <Link
          to="/workspace/settings"
          hash="build-pipeline"
          className={LINK_CLASS}
        >
          {t("usage.pipelineMinutesLink")}
        </Link>
        {between.trimEnd()}
      </span>
      <span className="block">
        <a
          href={PIPELINE_MINUTES_DOCS_URL}
          target="_blank"
          rel="noreferrer"
          className={LINK_CLASS}
        >
          {t("usage.pipelineMinutesLearnMore")}
        </a>
        {after}
      </span>
    </span>
  );
}

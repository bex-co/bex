import { GithubIcon } from "@/common/components/github-icon";
import { CREATE_INPUT_CLASS } from "@/common/components/create-form";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { Tabs, TabsList, TabsTrigger } from "@/common/components/ui/tabs";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCachedGitConnected } from "@/features/git/hooks/use-cached-git-connected";
import { RepoListSkeleton } from "@/features/services/components/repo-list-skeleton";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import {
  SOURCE_TAB_LIST_CLASS,
  SOURCE_TAB_TRIGGER_CLASS,
  SOURCE_TABS,
} from "@/features/services/lib/source-tabs";

// The source picker's pieces its loading frames draw too (w1/189): its tabs
// and its Connect GitHub prompt. Kept apart from the picker, like
// repo-list-skeleton.tsx, so the create pages' pending frames draw the same
// boxes without pulling the picker into their chunk.

export const CONNECT_PROMPT_CLASS =
  "flex flex-col items-center gap-3 rounded-lg border p-6 text-center";

/**
 * The GitHub tab's Connect GitHub prompt before the workspace's connections
 * are known: the prompt's own heading, sentence and button laid out
 * invisibly under bars, so it is the ready prompt's height in every language
 * and at every width (w4/434, w1/189).
 */
export function GitConnectPromptPreview() {
  const { t } = useTranslations();
  return (
    <div
      inert
      aria-busy="true"
      data-preview="git-connect"
      className={CONNECT_PROMPT_CLASS}
    >
      <Skeleton className="size-8 rounded-full" />
      <div>
        <p className="relative font-medium">
          <ReservedText>
            {t("services.createGitConnectPromptTitle")}
          </ReservedText>
        </p>
        <p className="relative mt-1 text-sm">
          <ReservedText>
            {t("services.createGitConnectPromptBody")}
          </ReservedText>
        </p>
      </div>
      <ReservedButton variant="default" className={CREATE_INPUT_CLASS}>
        <GithubIcon className="size-4" />
        {t("git.connectButton")}
      </ReservedButton>
    </div>
  );
}

/**
 * The source picker's frame (`titleKey={null}`, in a create row) on the
 * picker's own boxes: its tabs, each label laid out invisibly under a bar,
 * then the GitHub tab the page opens on.
 *
 * That tab draws what the loader's cached connections say: the search, the
 * accounts button and the repository list for a connected workspace, the
 * Connect GitHub prompt for one without. Until they are read the frame draws
 * the prompt, as the picker itself does while its own read is out.
 */
export function SourcePickerFrame({ tabs }: { tabs: readonly SourceTab[] }) {
  const { t } = useTranslations();
  const connected = useCachedGitConnected();
  return (
    // No tab is selected: the frame draws no brand-coloured rule.
    <Tabs value="">
      <TabsList variant="underline" className={SOURCE_TAB_LIST_CLASS}>
        {tabs.map((tab) => {
          const { icon: Icon, labelKey } = SOURCE_TABS[tab];
          return (
            <TabsTrigger
              key={tab}
              value={tab}
              className={SOURCE_TAB_TRIGGER_CLASS}
            >
              <span className="relative inline-flex min-w-0 items-center gap-1.5 max-sm:gap-1">
                <Icon className="invisible size-4" />
                <ReservedText>{t(labelKey)}</ReservedText>
              </span>
            </TabsTrigger>
          );
        })}
      </TabsList>
      <div className="mt-3 flex flex-col gap-2">
        {connected === true ? (
          <>
            <div
              className="flex flex-wrap gap-2"
              data-skeleton-region="source-toolbar"
            >
              <Skeleton className="h-11 min-w-26 flex-[999_1_6.5rem] sm:h-9" />
              <Skeleton className="h-11 w-36 sm:h-9 sm:w-42" />
            </div>
            <div data-skeleton-region="source-repositories">
              <RepoListSkeleton />
            </div>
          </>
        ) : (
          <div data-skeleton-region="source-connect">
            <GitConnectPromptPreview />
          </div>
        )}
      </div>
    </Tabs>
  );
}

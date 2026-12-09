import { useId } from "react";
import { GithubIcon } from "@/common/components/github-icon";
import { CREATE_INPUT_CLASS } from "@/common/components/create-form";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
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
 * picker's own boxes. A deploy link opens on Public Git with its URL filled.
 *
 * The GitHub tab draws the repository list for a workspace with a cached
 * connection and the Connect GitHub prompt while the connection is absent or
 * still loading.
 */
export function SourcePickerFrame({
  tabs,
  gitUrl,
}: {
  tabs: readonly SourceTab[];
  gitUrl?: string;
}) {
  const { t } = useTranslations();
  const gitUrlId = useId();
  return (
    <Tabs value={gitUrl ? "git" : ""}>
      <TabsList variant="underline" className={SOURCE_TAB_LIST_CLASS}>
        {tabs.map((tab) => {
          const { icon: Icon, labelKey } = SOURCE_TABS[tab];
          return (
            <TabsTrigger
              key={tab}
              value={tab}
              className={SOURCE_TAB_TRIGGER_CLASS}
            >
              {gitUrl ? (
                <>
                  <Icon className="size-4" />
                  {t(labelKey)}
                </>
              ) : (
                <span className="relative inline-flex min-w-0 items-center gap-1.5 max-sm:gap-1">
                  <Icon className="invisible size-4" />
                  <ReservedText>{t(labelKey)}</ReservedText>
                </span>
              )}
            </TabsTrigger>
          );
        })}
      </TabsList>
      {gitUrl ? (
        <TabsContent value="git" className="mt-3" tabIndex={-1}>
          <div className="space-y-2">
            <Label htmlFor={gitUrlId}>
              {t("services.createPublicUrlLabel")}
            </Label>
            <Input
              id={gitUrlId}
              className={CREATE_INPUT_CLASS}
              value={gitUrl}
              readOnly
            />
          </div>
        </TabsContent>
      ) : (
        <GitHubSourceFrame />
      )}
    </Tabs>
  );
}

function GitHubSourceFrame() {
  const connected = useCachedGitConnected();
  return (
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
  );
}

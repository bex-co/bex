import {
  memo,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { GitBranch, Check, Lock, TriangleAlert } from "lucide-react";
import { GithubIcon } from "@/common/components/github-icon";
import { useTranslations } from "@/common/hooks/use-translations";
import { useIsMobile } from "@/common/hooks/use-mobile";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
import {
  isValidGitUrl,
  parseGitHubPage,
  type GitHubPage,
} from "@/common/lib/utils/git-url";
import { isEnterPress } from "@/common/lib/confirm-on-enter";
import { cn } from "@/common/lib/utils/utils";
import { rewriteImageInput } from "@/common/lib/utils/docker-image";
import { CREATE_INPUT_CLASS } from "@/common/components/create-form";
import { useRepos, type RepoView } from "@/features/services/hooks/use-repos";
import { useGitConnection } from "@/features/git/hooks/use-git-connection";
import { useOnGitConnectionsChange } from "@/features/git/hooks/use-on-git-connections-change";
import { useConnectGitAccount } from "@/features/git/hooks/use-connect-git";
import { GitCredentialsMenu } from "@/features/git/components/git-credentials-menu";
import { useBranchLookup } from "@/features/git/hooks/use-branch-lookup";
import { splitRef } from "@/features/git/lib/branch-lookup";
import { RegistryCredentialSelect } from "@/features/services/components/registry-credential-select";
import { ImageCheckIcon } from "@/features/services/components/image-check-icon";
import { RepoError } from "@/features/services/components/repo-error";
import {
  imageFieldMessage,
  imageMessageSizerKeys,
  MESSAGE_TONE_CLASS,
  type ImageCheckMessages,
} from "@/features/services/lib/image-check-messages";
import type { ImageCheck } from "@/features/services/hooks/use-image-check";
import {
  REPO_HEADING_CLASS,
  REPO_LIST_CLASS,
  RepoListSkeleton,
} from "@/features/services/components/repo-list-skeleton";
import { sameRepo } from "@/features/services/lib/repo";
import {
  CONNECT_PROMPT_CLASS,
  GitConnectPromptPreview,
} from "@/features/services/components/source-picker-frame";
import {
  SOURCE_TAB_LIST_CLASS,
  SOURCE_TAB_TRIGGER_CLASS,
  SOURCE_TABS,
} from "@/features/services/lib/source-tabs";

/** Where a service's code comes from. */
export type SourceTab = "github" | "git" | "image" | "build-source";

// Update Source: the list takes the height the dialog has left, never under
// three rows, so the fields under it (Branch, Runtime) stay above the footer
// and the list is what gives way. A flex basis of 0 keeps the column's minimum
// at the list's minimum, so a dialog too short for even that scrolls its body
// rather than drawing the fields over the list.
const REPO_LIST_FILL_CLASS = "h-auto min-h-32 flex-[1_1_0] sm:h-auto";
// `min-h-full`, not `h-full`: a note taller than the list (two wrapped
// buttons in a list at its minimum) then scrolls from its top, where centring
// a fixed height cut the top off out of reach.
const REPO_LIST_NOTE_CLASS =
  "flex min-h-full flex-col items-center justify-center gap-2 px-6 text-center text-sm text-muted-foreground";

/** An action inside the list's note. The note is muted; its actions are not:
 *  "Try again" is the only way on from a failed list. */
function RepoListAction(
  props: Pick<ComponentProps<typeof Button>, "onClick" | "children">,
) {
  return (
    <Button
      variant="outline"
      size="sm"
      className="h-11 text-foreground sm:h-8"
      {...props}
    />
  );
}

/**
 * One repository in the list. Memoized: the list holds every repository the
 * workspace's connections grant, and an arrow key, a keystroke in a field
 * beside it or the accounts menu opening re-rendered all of them to change
 * two `tabIndex` attributes.
 */
const RepoRow = memo(function RepoRow({
  repo,
  selected,
  inUse,
  tabStop,
  revealRef,
  privateLabel,
  currentLabel,
  describedBy,
  onFocusRepo,
  onSelect,
}: {
  repo: RepoView;
  selected: boolean;
  /** The repository the service uses now, once another is chosen. */
  inUse: boolean;
  tabStop: boolean;
  revealRef: ((row: HTMLButtonElement | null) => void) | undefined;
  privateLabel: string;
  currentLabel: string;
  describedBy: string | undefined;
  onFocusRepo: (id: number) => void;
  onSelect: (repo: RepoView) => void;
}) {
  return (
    <button
      ref={revealRef}
      type="button"
      data-repo-row
      aria-pressed={selected}
      aria-describedby={describedBy}
      tabIndex={tabStop ? 0 : -1}
      onFocus={() => onFocusRepo(repo.id)}
      onClick={() => onSelect(repo)}
      className={cn(
        // relative: the phone's screen-reader-only "Private" is absolutely
        // placed, and outside a positioned row it escaped the scrolling list.
        "relative flex min-h-11 w-full items-center gap-2 px-3 py-2.5 text-left text-sm transition-colors hover:bg-muted",
        "focus-visible:bg-muted focus-visible:ring-[3px] focus-visible:ring-ring focus-visible:outline-none focus-visible:ring-inset",
        // A bar as well as a tint: on the dark surface the tint alone does
        // not show. Focus keeps the tint: the ring is what it adds.
        selected &&
          "bg-primary/5 shadow-[inset_2px_0_0_var(--primary)] hover:bg-primary/10 focus-visible:bg-primary/10 dark:bg-primary/15 dark:focus-visible:bg-primary/20",
      )}
    >
      <GithubIcon className="size-4 shrink-0 text-muted-foreground" />
      {/* A phone has no hover to read a cut-off name by, so there the name
          wraps instead. */}
      <span
        className="min-w-0 font-medium max-sm:[overflow-wrap:anywhere] sm:truncate"
        title={repo.fullName}
      >
        {repo.fullName}
      </span>
      {/* The spaces are for the row's accessible name: without them its parts
          ran together ("acme/apiPrivatemain"). Flex layout drops them on
          screen. */}{" "}
      {repo.private && (
        <>
          {/* Outlined: a filled pill is the hovered row's own grey and
              vanished on it. */}
          <Badge
            variant="outline"
            className="font-normal text-muted-foreground max-sm:sr-only"
          >
            {privateLabel}
          </Badge>
          <Lock
            className="size-3.5 shrink-0 text-muted-foreground sm:hidden"
            aria-hidden="true"
          />{" "}
        </>
      )}
      {/* The repository the service uses now keeps a tag once another is
          chosen: the way back short of Cancel. Beside the name from `sm`; on
          a phone plain text where the tick would be, so the name keeps its
          line at 360 px. */}
      {inUse && (
        <>
          <Badge
            variant="outline"
            className="font-normal text-muted-foreground max-sm:ml-auto max-sm:border-0 max-sm:px-0"
          >
            {currentLabel}
          </Badge>{" "}
        </>
      )}
      <span className="ml-auto hidden shrink-0 items-center gap-1 pl-2 font-mono text-xs text-muted-foreground sm:flex">
        <GitBranch className="size-3" aria-hidden="true" />
        {repo.defaultBranch}
      </span>
      {selected ? (
        <Check
          className="size-4 shrink-0 text-primary max-sm:ml-auto"
          aria-hidden="true"
        />
      ) : (
        // The tick's place, so the branches stay in a column. A phone gives
        // it to the tag.
        <span
          className={cn(
            "size-4 shrink-0 max-sm:ml-auto",
            inUse && "max-sm:hidden",
          )}
          aria-hidden="true"
        />
      )}
    </button>
  );
});

// Every panel holds its own focusable control (the search box, the connect
// button, a URL or image field), so a panel is no tab stop of its own
// (`tabIndex={-1}` over Radix's 0): Tab goes from the tabs straight to the
// control, which shows its own focus ring.
const TAB_CONTENT_PROPS = { className: "mt-3", tabIndex: -1 } as const;

/** The image tab's own state. Supplying it is what adds the tab. */
export type ImageSourceOption = {
  value: string;
  onChange: (image: string) => void;
  registryCredentialId: string;
  onRegistryCredentialChange: (id: string) => void;
  /** A server refusal of this image, shown under the field (w4/406). */
  serverError?: string | null;
  /**
   * The registry check before a service is created or switched to an image
   * (w1/m673), and which of Render's two forms this is. A Build Source has
   * none: Render checks only a service's image.
   */
  check?: { state: ImageCheck; messages: ImageCheckMessages };
};

const REPO_KEY_STEPS: Record<string, number | "first" | "last" | undefined> = {
  ArrowDown: 1,
  ArrowUp: -1,
  Home: "first",
  End: "last",
};

/** Why a typed URL cannot be a repository's. Where GitHub's pages are read
 *  (`onGitHubPage`), a file's page names no repository to build (w4/576). */
function gitUrlProblemKey(gitUrl: string, readsPages: boolean) {
  if (readsPages && parseGitHubPage(gitUrl)?.file) {
    return "services.createPublicUrlFileError";
  }
  return gitUrl === "" || isValidGitUrl(gitUrl)
    ? null
    : "services.createPublicUrlError";
}

/**
 * Source selection shared by create-service, create-Blueprint, and Update
 * Source: a connected GitHub repo, a public git URL, and — for services — a
 * prebuilt image.
 *
 * The repo search box, the repo list, and the GitHub connection state live
 * here because no caller reads them. The selection itself stays lifted: both
 * forms' submit payloads and name auto-fill depend on it.
 *
 * `image` carries the third tab's state, so its presence is what decides
 * whether that tab exists — a caller that cannot deploy an image (Blueprints)
 * simply omits it rather than passing a flag plus unused handlers. The same
 * goes for `buildSource`, the Update Source dialog's build source tab
 * (w2/m254), whose content the caller renders.
 */
export function ServiceSourcePicker({
  tab,
  onTabChange,
  selectedRepo,
  onSelectRepo,
  currentRepo = null,
  gitUrl,
  onGitUrlChange,
  onGitUrlEnter,
  onGitHubPage,
  repoError = null,
  image,
  buildSource,
  titleKey = "services.createSourceTitle",
  idPrefix = "svc",
  fillHeight = false,
  primed = false,
}: {
  tab: SourceTab;
  onTabChange: (tab: SourceTab) => void;
  selectedRepo: RepoView | null;
  onSelectRepo: (repo: RepoView) => void;
  /**
   * The clone URL of the repository in use (Update Source). Until the user
   * picks one, its row in the list is the selected one.
   */
  currentRepo?: string | null;
  gitUrl: string;
  /**
   * `linkReading`: the field held a link to a branch or folder, which is still
   * being read. It ends as `onGitHubPage` gets them, or with another URL.
   */
  onGitUrlChange: (url: string, linkReading: boolean) => void;
  /** Enter on a URL that names a repository: the customer is done with it, as
   *  with Render's Continue. */
  onGitUrlEnter?: () => void;
  /**
   * A pasted GitHub folder page leaves its repository in the field and hands
   * its branch and folder here when the field loses focus or on Enter, and a
   * file page is refused (w4/576). As on Render, the branch is the longest
   * start of the page's path that is a branch of the repository, and the
   * folder the rest (w2/m863); when none is, both are empty and the
   * repository's default branch deploys. A repository bex cannot read splits
   * at the first segment. Without it the field takes the URL as typed.
   */
  onGitHubPage?: (page: GitHubPage) => void;
  /** Why bex-api refused the repository the picker now holds
   *  (`useRepoRefusal`, whose `errorId` is `<idPrefix>-repo-error`). */
  repoError?: string | null;
  image?: ImageSourceOption;
  buildSource?: ReactNode;
  /** The picker's own heading; null when a create row's label names it. */
  titleKey?: string | null;
  idPrefix?: string;
  /**
   * The picker sits in a column of a set height (Update Source): it grows to
   * fill it, and the repository list takes the height the fields under it
   * leave.
   */
  fillHeight?: boolean;
  /**
   * The page's route loader reads the workspace's Git connections on every
   * entry (the create pages, `prefetchCreatePage`), so the picker's readers
   * mount from that read. Update Source reads them afresh.
   */
  primed?: boolean;
}) {
  const { t } = useTranslations();
  const isMobile = useIsMobile();
  const {
    repos,
    loading: reposLoading,
    error: reposError,
    refetch: refetchRepos,
  } = useRepos();
  const {
    connection,
    loading: connectionLoading,
    refetch: refetchConnection,
  } = useGitConnection({ primed });
  // In-place connect runs in a new tab so the create form survives (w8/m31),
  // through the single connect entry and its account chooser (ADR078 §3b).
  const { connect, busy: connecting } = useConnectGitAccount({ newTab: true });
  const { refBranch } = useBranchLookup();
  // The page whose branch is being read; another edit of the URL drops it.
  const pageReadRef = useRef<GitHubPage | null>(null);
  const [repoSearch, setRepoSearch] = useState("");
  const searchBox = useRef<HTMLInputElement>(null);
  const [credentialsOpen, setCredentialsOpen] = useState(false);
  // An account connected in the other tab, or disconnected from the menu.
  // useGitConnection above already polls the set.
  useOnGitConnectionsChange(refetchRepos, { poll: false, primed });

  const gitHubDisconnected =
    !connectionLoading && connection?.connected !== true;
  // While the connection read is out, a repository in use (Update Source) or
  // repositories already listed say the workspace is connected, so the tab
  // takes the list's shape at once. Waiting for the read alone showed a
  // connected workspace the connect prompt's skeleton, then swapped it for
  // the list. Once the read answers, it decides: repositories still cached
  // after a disconnect do not keep the list up.
  const showRepoList =
    connection?.connected === true ||
    (connectionLoading && (currentRepo !== null || repos.length > 0));
  const repoListPending =
    reposLoading || (connectionLoading && repos.length === 0);
  const tabs: SourceTab[] = [
    "github",
    "git",
    ...(image ? (["image"] as const) : []),
    ...(buildSource !== undefined ? (["build-source"] as const) : []),
  ];
  const imageMessage = image ? imageFieldMessage(t, image) : null;
  // Render's Update Image dialog says what the field is under its label.
  const imageDescribed = image?.check?.messages === "update";
  const imageInvalid = imageMessage?.tone === "error";
  // A check that failed with a credential marks that too.
  const credentialInvalid =
    image?.check?.state.status === "failed" &&
    image.registryCredentialId !== "";
  // The Git URL is marked and announced like the image reference (w21/052).
  const gitUrlProblem = gitUrlProblemKey(gitUrl, onGitHubPage !== undefined);
  const gitUrlError = gitUrlProblem ? t(gitUrlProblem) : repoError;
  const repoErrorId = `${idPrefix}-repo-error`;

  /** Reads which branch and folder a pasted folder page names; false when the
   *  field holds none. */
  function readGitHubPage(): boolean {
    const fill = onGitHubPage;
    const page = fill && parseGitHubPage(gitUrl);
    if (!fill || !page || page.file) return false;
    pageReadRef.current = page;
    onGitUrlChange(page.repo, true);
    const ref = page.rootDir ? `${page.branch}/${page.rootDir}` : page.branch;
    void refBranch(page.repo, ref).then((branch) => {
      if (pageReadRef.current !== page) return;
      onGitUrlChange(page.repo, false);
      fill(
        branch === null
          ? page
          : {
              ...page,
              branch,
              rootDir: branch ? splitRef(ref, branch).rest : "",
            },
      );
    });
    return true;
  }

  // When connected, GitCredentialsMenu owns the focus refetch. When disconnected
  // the menu isn't mounted, so the picker refreshes here to catch a connection
  // made from the empty-state Connect button's new tab (w8/m31).
  useEffect(() => {
    if (!gitHubDisconnected) return;
    const onFocus = () => {
      void refetchConnection();
      void refetchRepos();
    };
    window.addEventListener("focus", onFocus);
    return () => window.removeEventListener("focus", onFocus);
  }, [gitHubDisconnected, refetchConnection, refetchRepos]);

  const filteredRepos = useMemo(
    () =>
      repos.filter(
        (r) =>
          !repoSearch ||
          r.fullName.toLowerCase().includes(repoSearch.toLowerCase()),
      ),
    [repos, repoSearch],
  );

  // Group the filtered repos by GitHub account so a workspace connected to
  // several accounts (org + personal, ADR075) reads as sections rather than one
  // undifferentiated list. Insertion order (repos already arrive account-ordered
  // from the backend aggregate) is preserved.
  const repoGroups = useMemo(() => {
    const groups: { account: string; repos: RepoView[] }[] = [];
    const byAccount = new Map<string, RepoView[]>();
    for (const r of filteredRepos) {
      const key = r.accountLogin || "";
      let bucket = byAccount.get(key);
      if (!bucket) {
        bucket = [];
        byAccount.set(key, bucket);
        groups.push({ account: key, repos: bucket });
      }
      bucket.push(r);
    }
    return groups;
  }, [filteredRepos]);
  // Only label groups when there is more than one account to distinguish.
  const showAccountHeadings = repoGroups.length > 1;
  const currentRepoId = useMemo(
    () =>
      currentRepo === null
        ? null
        : (repos.find((r) => sameRepo(r.htmlUrl, currentRepo))?.id ?? null),
    [repos, currentRepo],
  );
  const selectedRepoId = selectedRepo ? selectedRepo.id : currentRepoId;
  // The selected row may sit below the list's fold (the repository in use,
  // among a hundred). When a list mounts with it out of view, scroll the list
  // (only the list, never the dialog or the page) to leave one row above it.
  // A row chosen in a list already placed is only brought fully into view: a
  // click on the half row at the list's foot must not move the list several
  // rows under the pointer.
  // Layout offsets, not bounding boxes: the dialog opens scaled, and boxes
  // read mid-animation came out 5% short, which left the list resting between
  // two rows whenever the repositories were already cached.
  // A row's ref runs before its list's, so a list not yet recorded here is
  // one that is mounting.
  const placedListRef = useRef<HTMLElement | null>(null);
  const markListPlaced = useCallback((list: HTMLElement | null) => {
    placedListRef.current = list;
  }, []);
  const revealSelected = useCallback((row: HTMLButtonElement | null) => {
    const list = row?.closest<HTMLElement>("[data-repo-list]");
    if (!row || !list) return;
    const firstPlacing = placedListRef.current !== list;
    const heading = row.parentElement?.querySelector<HTMLElement>(
      "[data-repo-heading]",
    );
    const headingHeight = heading?.offsetHeight ?? 0;
    const top = row.offsetTop - list.scrollTop;
    const bottom = top + row.offsetHeight;
    if (top >= headingHeight && bottom <= list.clientHeight) return;
    list.scrollTop = Math.max(
      0,
      firstPlacing
        ? row.offsetTop - headingHeight - row.offsetHeight
        : top < headingHeight
          ? row.offsetTop - headingHeight
          : row.offsetTop + row.offsetHeight - list.clientHeight,
    );
  }, []);
  // Every caller passes a new `onSelectRepo` each render; the rows are
  // memoized, so they get one that never changes and reads the latest.
  const onSelectRepoRef = useRef(onSelectRepo);
  useLayoutEffect(() => {
    onSelectRepoRef.current = onSelectRepo;
  });
  const selectRepoRow = useCallback(
    (repo: RepoView) => onSelectRepoRef.current(repo),
    [],
  );
  // The list is one tab stop, moved through with the arrow keys: a workspace
  // lists hundreds of repositories, and Tab has to reach the fields after them.
  const [focusedRepoId, setFocusedRepoId] = useState<number | null>(null);
  const repoTabStopId = useMemo(() => {
    const shown = (id: number | null) =>
      id !== null && filteredRepos.some((r) => r.id === id);
    if (shown(focusedRepoId)) return focusedRepoId;
    if (shown(selectedRepoId)) return selectedRepoId;
    return filteredRepos[0]?.id ?? null;
  }, [filteredRepos, focusedRepoId, selectedRepoId]);
  function moveRepoFocus(event: KeyboardEvent<HTMLDivElement>) {
    const step = REPO_KEY_STEPS[event.key];
    if (step === undefined) return;
    const rows = [
      ...event.currentTarget.querySelectorAll<HTMLButtonElement>(
        "button[data-repo-row]",
      ),
    ];
    const at = rows.indexOf(document.activeElement as HTMLButtonElement);
    if (at < 0) return;
    event.preventDefault();
    const to =
      step === "first"
        ? 0
        : step === "last"
          ? rows.length - 1
          : Math.min(rows.length - 1, Math.max(0, at + step));
    rows[to]?.focus();
  }

  const repoListClass = cn(REPO_LIST_CLASS, fillHeight && REPO_LIST_FILL_CLASS);
  const privateLabel = t("services.createRepoPrivateBadge");
  const currentLabel = t("services.createRepoCurrent");
  const openCredentials = (
    <RepoListAction onClick={() => setCredentialsOpen(true)}>
      {t("services.createRepoOpenCredentials")}
    </RepoListAction>
  );

  return (
    // Columns that grow, down to the repository list: with `fillHeight` the
    // list takes the height the parent has left. On a page nothing gives the
    // picker more than it needs and they are plain stacks.
    <div className={cn("flex flex-col gap-3", fillHeight && "grow")}>
      {titleKey ? <Label>{t(titleKey)}</Label> : null}
      <Tabs
        value={tab}
        onValueChange={(v) => onTabChange(v as SourceTab)}
        className="grow"
      >
        <TabsList variant="underline" className={SOURCE_TAB_LIST_CLASS}>
          {tabs.map((value) => {
            const { icon: Icon, labelKey } = SOURCE_TABS[value];
            return (
              <TabsTrigger
                key={value}
                value={value}
                className={SOURCE_TAB_TRIGGER_CLASS}
              >
                <Icon className="size-4" />
                {t(labelKey)}
              </TabsTrigger>
            );
          })}
        </TabsList>

        <TabsContent
          value="github"
          {...TAB_CONTENT_PROPS}
          className={cn(TAB_CONTENT_PROPS.className, "flex flex-col gap-2")}
        >
          {showRepoList ? (
            <>
              {/* One row at every width, the search straight above what it
                  filters. Stacked on a phone, the accounts button took a row
                  from the list. Beside it there the search is narrow, so its
                  placeholder is the one word; its name stays the full one. */}
              <div className="flex flex-wrap gap-2">
                {/* Where a language's accounts button leaves the search
                    under 104 px (Russian on a 360 px phone), the button
                    takes a line of its own instead of squeezing it. */}
                <Input
                  ref={searchBox}
                  className="h-11 min-w-26 flex-[999_1_6.5rem] sm:h-9"
                  placeholder={t(
                    isMobile
                      ? "services.createRepoSearchShort"
                      : "services.createRepoSearchPlaceholder",
                  )}
                  value={repoSearch}
                  onChange={(e) => setRepoSearch(e.target.value)}
                  aria-label={t("services.createRepoSearchPlaceholder")}
                />
                <GitCredentialsMenu
                  open={credentialsOpen}
                  onOpenChange={setCredentialsOpen}
                  primed={primed}
                />
              </div>
              {repoListPending ? (
                <RepoListSkeleton
                  className={fillHeight ? REPO_LIST_FILL_CLASS : undefined}
                />
              ) : reposError && repos.length === 0 ? (
                <div data-repo-list className={repoListClass}>
                  <div role="alert" className={REPO_LIST_NOTE_CLASS}>
                    <TriangleAlert
                      className="size-5 text-destructive"
                      aria-hidden="true"
                    />
                    <p className="text-foreground">
                      {t("services.createRepoLoadError")}
                    </p>
                    <RepoListAction onClick={() => void refetchRepos()}>
                      {t("common.tryAgain")}
                    </RepoListAction>
                  </div>
                </div>
              ) : filteredRepos.length === 0 ? (
                <div data-repo-list className={repoListClass}>
                  <div className={REPO_LIST_NOTE_CLASS}>
                    <p className="font-medium text-foreground">
                      {t(
                        repoSearch
                          ? "services.createRepoNoMatch"
                          : "services.createRepoEmpty",
                      )}
                    </p>
                    <p>
                      {t(
                        repoSearch
                          ? "services.createRepoNoMatchHint"
                          : "services.createRepoEmptyHint",
                      )}
                    </p>
                    {repoSearch ? (
                      <div className="flex flex-wrap justify-center gap-2">
                        <RepoListAction
                          onClick={() => {
                            setRepoSearch("");
                            searchBox.current?.focus();
                          }}
                        >
                          {t("services.createRepoClearSearch")}
                        </RepoListAction>
                        {openCredentials}
                      </div>
                    ) : (
                      openCredentials
                    )}
                  </div>
                </div>
              ) : (
                // eslint-disable-next-line jsx-a11y-x/no-noninteractive-element-interactions -- the group only moves focus between its own buttons; each row is the control
                <div
                  ref={markListPlaced}
                  role="group"
                  aria-label={t("services.createRepoListLabel")}
                  data-repo-list
                  className={repoListClass}
                  onKeyDown={moveRepoFocus}
                >
                  {repoGroups.map((group) => (
                    <div key={group.account || "_"}>
                      {showAccountHeadings && group.account && (
                        <div data-repo-heading className={REPO_HEADING_CLASS}>
                          <span className="min-w-0 truncate">
                            {group.account}
                          </span>
                          <span className="shrink-0 tabular-nums">
                            {group.repos.length}
                          </span>
                        </div>
                      )}
                      {group.repos.map((r) => {
                        const selected = r.id === selectedRepoId;
                        return (
                          <RepoRow
                            key={r.id}
                            repo={r}
                            selected={selected}
                            inUse={!selected && r.id === currentRepoId}
                            tabStop={r.id === repoTabStopId}
                            revealRef={selected ? revealSelected : undefined}
                            privateLabel={privateLabel}
                            currentLabel={currentLabel}
                            describedBy={
                              selected && repoError ? repoErrorId : undefined
                            }
                            onFocusRepo={setFocusedRepoId}
                            onSelect={selectRepoRow}
                          />
                        );
                      })}
                    </div>
                  ))}
                </div>
              )}
            </>
          ) : connectionLoading ? (
            // The connect prompt's anatomy, the state a workspace sees until
            // it connects GitHub: a bare block was ~95 px shorter, so the
            // whole form jumped when the connections read settled (w4/434).
            <GitConnectPromptPreview />
          ) : (
            <div className={CONNECT_PROMPT_CLASS}>
              <GithubIcon className="size-8 text-muted-foreground" />
              <div>
                <p className="font-medium">
                  {t("services.createGitConnectPromptTitle")}
                </p>
                <p className="mt-1 text-sm text-muted-foreground">
                  {t("services.createGitConnectPromptBody")}
                </p>
              </div>
              <Button
                onClick={connect}
                disabled={connecting}
                className={CREATE_INPUT_CLASS}
              >
                <GithubIcon className="size-4" />
                {t("git.connectButton")}
              </Button>
            </div>
          )}
          <RepoError id={repoErrorId} error={repoError} />
        </TabsContent>

        <TabsContent value="git" {...TAB_CONTENT_PROPS}>
          <div className="space-y-2">
            <Label htmlFor={`${idPrefix}-git-url`}>
              {t("services.createPublicUrlLabel")}
            </Label>
            <Input
              id={`${idPrefix}-git-url`}
              className={CREATE_INPUT_CLASS}
              value={gitUrl}
              onChange={(e) => {
                pageReadRef.current = null;
                onGitUrlChange(e.target.value, false);
              }}
              onBlur={readGitHubPage}
              onKeyDown={(event) => {
                if (!isEnterPress(event)) return;
                // As Render's Connect does. A form around the picker would
                // send the link before its branch and folder are known.
                if (readGitHubPage()) {
                  event.preventDefault();
                } else if (
                  onGitUrlEnter &&
                  !gitUrlProblem &&
                  sameRepo(gitUrl, gitUrl)
                ) {
                  // The key's own action would land where the focus goes.
                  event.preventDefault();
                  onGitUrlEnter();
                }
              }}
              placeholder={t("services.createPublicUrlPlaceholder")}
              autoComplete="off"
              aria-invalid={gitUrlError !== null}
              aria-describedby={gitUrlError !== null ? repoErrorId : undefined}
            />
            <RepoError id={repoErrorId} error={gitUrlError} />
          </div>
        </TabsContent>

        {image && (
          <TabsContent value="image" {...TAB_CONTENT_PROPS}>
            <div className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor={`${idPrefix}-image`}>
                  {t("services.createImageLabel")}
                </Label>
                {imageDescribed ? (
                  <p
                    id={`${idPrefix}-image-description`}
                    className="text-sm text-muted-foreground"
                  >
                    {t("services.imageUrlDescription")}
                  </p>
                ) : null}
                <div className="relative">
                  <Input
                    id={`${idPrefix}-image`}
                    className={cn(CREATE_INPUT_CLASS, "pr-9")}
                    value={image.value}
                    // Render's rewrite of a URL or `docker pull` command
                    // (w1/233). A paste it rewrites checks at once; any other
                    // paste waits for the pause, as Render's does.
                    onChange={(e) =>
                      image.onChange(
                        rewriteImageInput(e.target.value) || e.target.value,
                      )
                    }
                    onPaste={(e) => {
                      if (rewriteImageInput(e.clipboardData.getData("text")))
                        image.check?.state.notePaste();
                    }}
                    placeholder={t("services.createImagePlaceholder")}
                    autoComplete="off"
                    spellCheck={false}
                    aria-invalid={imageInvalid}
                    aria-describedby={
                      [
                        imageDescribed && `${idPrefix}-image-description`,
                        imageMessage && `${idPrefix}-image-message`,
                      ]
                        .filter(Boolean)
                        .join(" ") || undefined
                    }
                  />
                  {image.check ? (
                    <ImageCheckIcon
                      status={image.check.state.status}
                      invalid={imageInvalid}
                      checkingLabel={t("services.imageCheckChecking")}
                    />
                  ) : null}
                </div>
                {/* One grid cell holds every sentence the line can say,
                    invisible, so the line is as tall as the longest: a check
                    starting, answering, or answering differently never moves
                    what is below. */}
                <div className="grid text-sm" data-testid="image-message-line">
                  {(image.check
                    ? imageMessageSizerKeys(image.check.messages)
                    : []
                  ).map((key) => (
                    <p
                      key={key}
                      aria-hidden="true"
                      className="invisible col-start-1 row-start-1"
                    >
                      {t(key)}
                    </p>
                  ))}
                  {imageMessage ? (
                    <p
                      id={`${idPrefix}-image-message`}
                      role={imageMessage.tone === "error" ? "alert" : undefined}
                      className={cn(
                        "col-start-1 row-start-1",
                        MESSAGE_TONE_CLASS[imageMessage.tone],
                      )}
                    >
                      {imageMessage.text}
                    </p>
                  ) : null}
                </div>
              </div>
              <RegistryCredentialSelect
                id={`${idPrefix}-registry-credential-image`}
                value={image.registryCredentialId}
                onValueChange={image.onRegistryCredentialChange}
                description={t("services.createRegistryCredentialDescription")}
                // Render's two service image forms, the checked ones (create
                // and Update Image), list only the image registry's
                // credentials; a Build Source's lists them all (w4/735).
                image={image.check ? image.value : undefined}
                // Render's rule: a public image that deploys as it is needs
                // no credential.
                disabled={
                  image.check?.state.status === "deployable" &&
                  image.registryCredentialId === ""
                }
                invalid={credentialInvalid}
                describedBy={
                  credentialInvalid && imageMessage
                    ? `${idPrefix}-image-message`
                    : undefined
                }
              />
            </div>
          </TabsContent>
        )}
        {buildSource !== undefined && (
          <TabsContent value="build-source" {...TAB_CONTENT_PROPS}>
            {buildSource}
          </TabsContent>
        )}
      </Tabs>
    </div>
  );
}

import { useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { ArrowLeft, Box, MoreHorizontal } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { ClearFilters } from "@/common/components/clear-filters";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/common/components/ui/sheet";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { Badge } from "@/common/components/ui/badge";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@/common/components/ui/tabs";
import { LocalDateTime } from "@/common/components/local-time";
import { formatDuration } from "@/common/lib/format/format-duration";
import { useDebounce } from "@/common/hooks/use-debounce";
import { useTranslations } from "@/common/hooks/use-translations";
import type { SandboxBuildFieldsFragment } from "@/graphql/definitions";
import {
  useCursorPages,
  useGroupImageSources,
  useImageVersion,
  useImageVersions,
  useSandboxesStartedFrom,
  type ImageSourceRow,
} from "@/features/sandbox-group-pages/hooks/use-group-pages";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import {
  imageFailureKey,
  imageSourceStatus,
  isBuildInProgress,
  shortDigest,
} from "@/features/sandbox-group-pages/lib/sandbox-view";
import {
  cliCreateSandbox,
  cliImportImage,
  IMAGE_SDK_FILE,
  sdkImportImage,
  sdkStartFromImage,
  START_FROM_IMAGE_SDK_FILE,
} from "@/features/sandbox-group-pages/lib/starter-code";
import {
  BuildStatusBadge,
  DetailRow,
  IdWithCopy,
  LoadError,
  PagingControls,
  SearchBox,
  StarterPanel,
  StarterTabs,
  StartedSandboxesList,
} from "./parts";
import { ImagesListSkeleton } from "./group-page-skeletons";
import { ImageDrawerSkeleton } from "./drawer-frames";
import {
  IMAGE_DRAWER_TABS,
  type ImageDrawerTab,
} from "@/features/sandbox-group-pages/lib/drawer-tabs";

const TAB_LABEL = {
  versions: "sandboxGroupPages.tabVersions",
  details: "sandboxGroupPages.tabDetails",
  sandboxes: "sandboxGroupPages.navSandboxes",
} as const;

/** What a Create sandbox action starts from: a version, or an image by name. */
interface CreateTarget {
  name: string;
  versionId?: string;
}

/** A failure reason in Render's words where they have them. */
function FailureReason({ reason }: { reason: string | null }) {
  const { t } = useTranslations();
  if (!reason) return null;
  const known = imageFailureKey(reason);
  return (
    <span className="text-muted-foreground block text-xs">
      {known ? t(known.key, known.params) : reason}
    </span>
  );
}

function sourceRef(source: {
  repository: string;
  image: string;
  reference: string;
}) {
  const sep = source.reference.startsWith("sha256:") ? "@" : ":";
  return `${source.repository}/${source.image}${sep}${source.reference}`;
}

/**
 * A sandbox group's Images page, Render's (w1/m658): one row per
 * image name with its status, latest version and latest available one, and
 * a drawer with the name's versions, its details and the sandboxes started
 * from it. `openVersion` opens one version in the drawer instead (w22/066).
 * Images are imported with the CLI or an SDK; the page imports and deletes
 * nothing, as Render's does not.
 */
export function ImagesPage({
  openImage,
  openTab,
  openVersion,
  onOpen,
  onClose,
}: {
  openImage: string | undefined;
  openTab: ImageDrawerTab;
  openVersion?: string;
  onOpen: (name: string, tab?: ImageDrawerTab) => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const [search, setSearch] = useState("");
  const box = useRef<HTMLInputElement>(null);
  const pages = useCursorPages();
  const query = useDebounce(search);
  const list = useGroupImageSources(
    group.id,
    group.ownerId,
    query,
    pages.cursor,
  );
  // A new search starts again at the first page.
  const onSearch = (value: string) => {
    setSearch(value);
    pages.reset();
  };
  const empty = !list.loading && !list.error && list.sources.length === 0;

  return (
    <div className="space-y-6">
      <div data-skeleton-region="images-toolbar" className="flex">
        <SearchBox
          ref={box}
          value={search}
          onChange={onSearch}
          placeholder={t("sandboxGroupPages.searchImages")}
        />
      </div>
      {list.loading ? (
        <ImagesListSkeleton />
      ) : list.error ? (
        <LoadError
          title={t("sandboxGroupPages.loadImagesError")}
          onRetry={() => void list.refetch()}
        />
      ) : empty && search.trim() !== "" ? (
        <div className="flex flex-col items-center gap-2 rounded-lg border py-10 text-center">
          <p className="text-sm font-medium">
            {t("sandboxGroupPages.noMatchingImages")}
          </p>
          <ClearFilters
            first={() => box.current}
            onClear={() => {
              onSearch("");
            }}
          >
            {t("sandboxGroupPages.clearFilters")}
          </ClearFilters>
        </div>
      ) : empty ? (
        <StarterPanel
          title={t("sandboxGroupPages.firstImageTitle")}
          description={t("sandboxGroupPages.firstImageDescription")}
          workspaceId={group.ownerId}
          cli={[
            {
              title: t("sandboxGroupPages.starterImportImage"),
              command: cliImportImage(group.id),
            },
            {
              title: t("sandboxGroupPages.starterStartFromImage"),
              command: cliCreateSandbox(group.id, "agent-runtime"),
            },
          ]}
          sdk={{
            title: t("sandboxGroupPages.starterImportCode"),
            file: IMAGE_SDK_FILE,
            code: (language, apiBaseUrl) =>
              sdkImportImage(language, {
                apiBaseUrl,
                workspaceId: group.ownerId,
                sandboxGroupId: group.id,
              }),
          }}
        />
      ) : (
        <ImageTable rows={list.sources} onOpen={(name) => onOpen(name)} />
      )}
      <PagingControls
        page={pages.page}
        hasMore={list.hasMore}
        onPrevious={pages.previous}
        onNext={() => pages.next(list.cursor)}
      />
      {openImage ? (
        <ImageDrawer
          name={openImage}
          tab={openTab}
          versionId={openVersion}
          source={list.sources.find((s) => s.name === openImage) ?? null}
          onTabChange={(tab) => onOpen(openImage, tab)}
          onBack={() => onOpen(openImage)}
          onClose={onClose}
        />
      ) : null}
    </div>
  );
}

function ImageStatus({ row }: { row: ImageSourceRow }) {
  const { t } = useTranslations();
  const key = imageSourceStatus(row);
  const variant =
    key === "sandboxGroupPages.imageAvailable"
      ? "success"
      : key === "sandboxGroupPages.imageUnavailable"
        ? "destructive"
        : "secondary";
  return <Badge variant={variant}>{t(key)}</Badge>;
}

function ImageTable({
  rows,
  onOpen,
}: {
  rows: ImageSourceRow[];
  onOpen: (name: string) => void;
}) {
  const { t } = useTranslations();
  return (
    <>
      <div className="hidden overflow-hidden rounded-lg border md:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("sandboxGroupPages.colImage")}</TableHead>
              <TableHead>{t("sandboxGroupPages.colStatus")}</TableHead>
              <TableHead>{t("sandboxGroupPages.colSourceImage")}</TableHead>
              <TableHead>{t("sandboxGroupPages.colLatestAvailable")}</TableHead>
              <TableHead>{t("sandboxGroupPages.colUpdated")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow
                key={row.name}
                className="cursor-pointer"
                onClick={() => onOpen(row.name)}
              >
                <TableCell className="max-w-56">
                  <button
                    type="button"
                    className="block max-w-full truncate text-left font-medium hover:underline"
                    onClick={(e) => {
                      e.stopPropagation();
                      onOpen(row.name);
                    }}
                  >
                    {row.name}
                  </button>
                </TableCell>
                <TableCell>
                  <ImageStatus row={row} />
                  {row.latestBuild.status === "failed" ? (
                    <FailureReason reason={row.latestBuild.failureReason} />
                  ) : null}
                </TableCell>
                <TableCell className="max-w-64 truncate font-mono text-xs">
                  {sourceRef(row.source)}
                </TableCell>
                <TableCell className="font-mono text-xs">
                  {row.latestSucceededBuild
                    ? shortDigest(row.latestSucceededBuild.sourceDigest)
                    : "—"}
                </TableCell>
                <TableCell className="text-muted-foreground text-sm">
                  <LocalDateTime value={row.latestBuild.createdAt} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <ul className="space-y-2 md:hidden">
        {rows.map((row) => (
          <li key={row.name}>
            <button
              type="button"
              className="w-full space-y-1 rounded-lg border p-3 text-left"
              onClick={() => onOpen(row.name)}
            >
              <span className="flex items-center justify-between gap-2">
                <span className="truncate text-sm font-medium">{row.name}</span>
                <ImageStatus row={row} />
              </span>
              <span className="text-muted-foreground block truncate font-mono text-xs">
                {sourceRef(row.source)}
              </span>
            </button>
          </li>
        ))}
      </ul>
    </>
  );
}

function ImageDrawer({
  name,
  tab,
  versionId,
  source,
  onTabChange,
  onBack,
  onClose,
}: {
  name: string;
  tab: ImageDrawerTab;
  versionId: string | undefined;
  source: ImageSourceRow | null;
  onTabChange: (tab: ImageDrawerTab) => void;
  onBack: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const [creating, setCreating] = useState<CreateTarget | null>(null);
  const { versions, loading, error, refetch } = useImageVersions(
    group.id,
    group.ownerId,
    name,
  );
  const latestAvailable =
    source?.latestSucceededBuild ??
    versions.find((v) => v.status === "succeeded") ??
    null;
  // A version off the drawer's page of versions is read by its id, and opens
  // only when it is a version of this image, as on Render.
  const listed = versionId ? versions.find((v) => v.id === versionId) : null;
  const byId = useImageVersion(
    group.id,
    group.ownerId,
    versionId && !listed && !loading ? versionId : null,
  );
  const version = listed ?? (byId?.name === name ? byId : null);
  // Read only for its own tab.
  const started = useSandboxesStartedFrom(
    group.id,
    group.ownerId,
    tab === "sandboxes" && !version && versions.length > 0
      ? { buildIds: versions.map((v) => v.id) }
      : null,
  );
  return (
    <Sheet open onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side="right"
        className="w-full gap-0 overflow-y-auto sm:max-w-xl"
      >
        {loading ? (
          <>
            <SheetTitle className="sr-only">{name}</SheetTitle>
            <ImageDrawerSkeleton tab={tab} />
          </>
        ) : error ? (
          <div className="p-4 pr-12">
            <SheetTitle className="sr-only">{name}</SheetTitle>
            <LoadError
              title={t("sandboxGroupPages.loadImagesError")}
              onRetry={() => void refetch()}
            />
          </div>
        ) : version ? (
          <VersionView
            name={name}
            version={version}
            latest={latestAvailable?.id === version.id}
            onBack={onBack}
            onCreate={() => setCreating({ name, versionId: version.id })}
          />
        ) : versions.length === 0 ? (
          <SheetHeader>
            <SheetTitle>{t("sandboxGroupPages.imageGoneTitle")}</SheetTitle>
            <SheetDescription>
              {t("sandboxGroupPages.imageGoneDescription", { name })}
            </SheetDescription>
          </SheetHeader>
        ) : (
          <>
            <SheetHeader className="border-b pr-12">
              <div className="flex min-h-8 items-center gap-2">
                <SheetTitle className="truncate">{name}</SheetTitle>
                {source ? <ImageStatus row={source} /> : null}
                <CreateSandboxMenu
                  label={t("sandboxGroupPages.imageActions")}
                  item={t("sandboxGroupPages.createFromLatestVersion")}
                  disabled={!latestAvailable}
                  onSelect={() => setCreating({ name })}
                />
              </div>
              <SheetDescription className="font-mono text-xs">
                {sourceRef(versions[0].source)}
              </SheetDescription>
            </SheetHeader>
            <Tabs
              value={tab}
              onValueChange={(value) => onTabChange(value as ImageDrawerTab)}
              className="gap-0"
            >
              <TabsList variant="underline" className="justify-start px-2">
                {IMAGE_DRAWER_TABS.map((key) => (
                  <TabsTrigger
                    key={key}
                    value={key}
                    className="px-3 py-2 text-sm"
                  >
                    {t(TAB_LABEL[key])}
                  </TabsTrigger>
                ))}
              </TabsList>
              <TabsContent value="versions" className="p-4">
                <ul className="divide-y rounded-lg border">
                  {versions.map((v) => (
                    <li key={v.id} className="space-y-1 p-3">
                      <div className="flex items-center justify-between gap-2">
                        <Link
                          to="/sandbox-groups/$sandboxGroupId/images"
                          params={{ sandboxGroupId: group.id }}
                          search={{ image: name, version: v.id }}
                          className="truncate font-mono text-xs hover:underline"
                        >
                          {v.id}
                        </Link>
                        <BuildStatusBadge
                          status={v.status}
                          latest={latestAvailable?.id === v.id}
                        />
                      </div>
                      <div className="text-muted-foreground flex flex-wrap gap-x-3 text-xs">
                        <span>{v.source.reference}</span>
                        <span className="font-mono">
                          {shortDigest(v.sourceDigest)}
                        </span>
                        <LocalDateTime value={v.createdAt} />
                      </div>
                      {v.status === "failed" ? (
                        <FailureReason reason={v.failureReason} />
                      ) : null}
                      {isBuildInProgress(v.status) ? (
                        <span className="text-muted-foreground block text-xs">
                          {t("sandboxGroupPages.imageImportingHelp")}
                        </span>
                      ) : null}
                    </li>
                  ))}
                </ul>
              </TabsContent>
              <TabsContent value="details" className="p-4">
                <dl className="divide-y">
                  <DetailRow
                    label={t("sandboxGroupPages.detailLatestAvailable")}
                  >
                    {latestAvailable ? (
                      <span className="font-mono text-xs">
                        {latestAvailable.id}
                      </span>
                    ) : (
                      "—"
                    )}
                  </DetailRow>
                  <DetailRow label={t("sandboxGroupPages.detailImageSource")}>
                    {versions[0].source.repository}
                  </DetailRow>
                  <DetailRow label={t("sandboxGroupPages.detailImage")}>
                    <span className="font-mono text-xs">
                      {sourceRef(versions[0].source)}
                    </span>
                  </DetailRow>
                  <DetailRow label={t("sandboxGroupPages.detailDigest")}>
                    <span className="font-mono text-xs break-all">
                      {(latestAvailable ?? versions[0]).sourceDigest}
                    </span>
                  </DetailRow>
                  <DetailRow label={t("sandboxGroupPages.detailVersionId")}>
                    <span className="font-mono text-xs">
                      {(latestAvailable ?? versions[0]).id}
                    </span>
                  </DetailRow>
                </dl>
              </TabsContent>
              <TabsContent value="sandboxes" className="p-4">
                <StartedSandboxesList
                  groupId={group.id}
                  sandboxes={started.sandboxes}
                  loading={started.loading}
                  empty={t("sandboxGroupPages.noSandboxesFromImage")}
                />
              </TabsContent>
            </Tabs>
          </>
        )}
        <CreateSandboxDialog
          target={creating}
          onClose={() => setCreating(null)}
        />
      </SheetContent>
    </Sheet>
  );
}

/**
 * One version of an image, Render's (w22/066): back to the image, the
 * version's id and status, why a failed import failed, then its General and
 * Source details.
 */
function VersionView({
  name,
  version,
  latest,
  onBack,
  onCreate,
}: {
  name: string;
  version: SandboxBuildFieldsFragment;
  latest: boolean;
  onBack: () => void;
  onCreate: () => void;
}) {
  const { t, i18n } = useTranslations();
  const { createdAt, finishedAt } = version;
  const durationMs =
    createdAt && finishedAt
      ? Date.parse(finishedAt) - Date.parse(createdAt)
      : NaN;
  return (
    <>
      <SheetHeader className="border-b pr-12">
        <button
          type="button"
          onClick={onBack}
          aria-label={t("sandboxGroupPages.backToImage", { name })}
          className="text-muted-foreground hover:text-foreground inline-flex min-w-0 items-center gap-1.5 self-start text-sm"
        >
          <ArrowLeft className="size-4 shrink-0" aria-hidden="true" />
          <span className="truncate">{name}</span>
        </button>
        <div className="flex min-h-8 items-center gap-2">
          <SheetTitle className="truncate font-mono text-sm">
            {version.id}
          </SheetTitle>
          <BuildStatusBadge status={version.status} latest={latest} />
          <CreateSandboxMenu
            label={t("sandboxGroupPages.versionActions")}
            item={t("sandboxGroupPages.createFromThisVersion")}
            disabled={version.status !== "succeeded"}
            onSelect={onCreate}
          />
        </div>
        <SheetDescription className="font-mono text-xs">
          {sourceRef(version.source)}
        </SheetDescription>
        {version.status === "failed" ? (
          <VersionFailure reason={version.failureReason} />
        ) : null}
      </SheetHeader>
      <div className="space-y-6 p-4">
        <section className="space-y-2">
          <h3 className="text-sm font-semibold">
            {t("sandboxGroupPages.general")}
          </h3>
          <dl className="divide-y">
            <DetailRow label={t("sandboxGroupPages.detailDigest")}>
              {version.sourceDigest ? (
                <IdWithCopy
                  id={version.sourceDigest}
                  text={shortDigest(version.sourceDigest)}
                  label={t("sandboxGroupPages.copyDigest")}
                />
              ) : (
                "—"
              )}
            </DetailRow>
            <DetailRow label={t("sandboxGroupPages.detailStarted")}>
              <LocalDateTime value={createdAt} />
            </DetailRow>
            <DetailRow label={t("sandboxGroupPages.detailFinished")}>
              <LocalDateTime value={finishedAt} />
            </DetailRow>
            <DetailRow label={t("sandboxGroupPages.detailDuration")}>
              {Number.isFinite(durationMs)
                ? formatDuration(durationMs, i18n.language)
                : "—"}
            </DetailRow>
          </dl>
        </section>
        <section className="space-y-2">
          <h3 className="text-sm font-semibold">
            {t("sandboxGroupPages.detailImageSource")}
          </h3>
          <dl className="divide-y">
            <DetailRow label={t("sandboxGroupPages.detailImage")}>
              <span className="font-mono text-xs break-all">
                {sourceRef(version.source)}
              </span>
            </DetailRow>
          </dl>
        </section>
      </div>
    </>
  );
}

/**
 * Why a version's import failed, Render's banner: its words for a reason it
 * knows, else that an internal error stopped it, with the reason beneath.
 */
function VersionFailure({ reason }: { reason: string | null }) {
  const { t } = useTranslations();
  const known = reason ? imageFailureKey(reason) : null;
  return (
    <Alert variant="destructive" className="mt-2">
      <AlertDescription>
        <span>
          {known
            ? t(known.key, known.params)
            : reason
              ? t("sandboxGroupPages.imageVersionInternalError")
              : t("sandboxGroupPages.imageVersionFailed")}
        </span>
        {reason && !known ? (
          <span className="font-mono text-xs break-all">{reason}</span>
        ) : null}
      </AlertDescription>
    </Alert>
  );
}

/** Render's actions menu of an image or a version: one Create sandbox item. */
function CreateSandboxMenu({
  label,
  item,
  disabled,
  onSelect,
}: {
  label: string;
  item: string;
  disabled: boolean;
  onSelect: () => void;
}) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="icon-sm"
          variant="ghost"
          className="ml-auto"
          aria-label={label}
        >
          <MoreHorizontal className="size-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem disabled={disabled} onSelect={() => onSelect()}>
          <Box className="size-4" aria-hidden="true" />
          {item}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * Render's "Create sandboxes from this version" and "… from this image"
 * (w22/066): the CLI command and SDK starter code that start a sandbox from
 * a version by its id, or from an image by name.
 */
function CreateSandboxDialog({
  target,
  onClose,
}: {
  target: CreateTarget | null;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const fromVersion = Boolean(target?.versionId);
  return (
    <Dialog open={target !== null} onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-2xl" aria-describedby={undefined}>
        <DialogHeader>
          <DialogTitle>
            {fromVersion
              ? t("sandboxGroupPages.createFromVersionTitle")
              : t("sandboxGroupPages.createFromImageTitle")}
          </DialogTitle>
        </DialogHeader>
        {target ? (
          <div className="min-w-0">
            <StarterTabs
              workspaceId={group.ownerId}
              cli={[
                {
                  title: fromVersion
                    ? t("sandboxGroupPages.starterCreateFromVersion")
                    : t("sandboxGroupPages.starterCreateFromImage"),
                  command: cliCreateSandbox(
                    group.id,
                    target.versionId ?? target.name,
                  ),
                },
              ]}
              sdk={{
                title: t("sandboxGroupPages.starterSetUpCode"),
                description: fromVersion
                  ? t("sandboxGroupPages.starterFromVersionCode")
                  : t("sandboxGroupPages.starterFromImageCode"),
                file: START_FROM_IMAGE_SDK_FILE,
                code: (language, apiBaseUrl) =>
                  sdkStartFromImage(language, {
                    apiBaseUrl,
                    workspaceId: group.ownerId,
                    sandboxGroupId: group.id,
                    imageName: target.name,
                    versionId: target.versionId,
                  }),
              }}
            />
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

import {
  ChevronDown,
  Download,
  FilePlus2,
  FileUp,
  FoldVertical,
  Pencil,
  Plus,
  UnfoldVertical,
  type LucideIcon,
} from "lucide-react";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  COMPACT_LIST_MIN_ROWS,
  type CompactEnvList,
} from "@/features/services/hooks/use-compact-env-lists";
import {
  REPRESENTATIVE_ENV_ROWS,
  environmentCardCopy,
  type EnvironmentEditorCopy,
} from "@/features/services/lib/env-lists";

/**
 * The environment lists' geometry, read from the page's width rather than the
 * window's (`@container/page`): beside the sidebar a 768px tablet leaves the
 * cards about 460px, which is a phone's layout, not a table's.
 *
 * Narrow: each row is two lines, the name on its own line (a file name keeps
 * "service-account.json" whole) and the value under it with Reveal and copy
 * beside the value. From `@2xl` (672px of page) the list is
 * one table: a column-label row and the rows' box share the parent's columns
 * through `subgrid`, so names, values and actions line up from row to row.
 */
export const ENV_LIST_CLASS =
  "@2xl/page:grid @2xl/page:grid-cols-[minmax(0,2fr)_minmax(0,3fr)_auto] @2xl/page:gap-x-4";

/**
 * The rows under the labels, in a box of their own so a long list can scroll
 * in it while the labels stay above (w1/178). The first row starts at the
 * labels' divider; on a narrow page, with no labels, it starts at the top.
 */
export const ENV_LIST_ROWS_CLASS =
  "divide-y @2xl/page:col-span-full @2xl/page:grid @2xl/page:grid-cols-subgrid @2xl/page:[&>:first-child]:pt-3";

/**
 * Render's compact list (`max-h-[490px] overflow-y-auto` on its `tbody`): at
 * `COMPACT_LIST_MIN_ROWS` rows or more, until Show more or Edit opens it.
 */
export const ENV_LIST_ROWS_CAPPED_CLASS = "max-h-[490px] overflow-y-auto";

/**
 * A card's header on the environment pages: the title over its description,
 * and the card's actions beside them once the page is wide enough
 * (`@2xl/page`, as the rows) or under them before that. The pending frames in
 * route-skeletons.tsx use the same classes.
 */
export const ENV_CARD_HEADER_CLASS =
  "grid-cols-1 grid-rows-none @2xl/page:grid-cols-[minmax(0,1fr)_auto] @2xl/page:grid-rows-[auto_auto]";
export const ENV_CARD_ACTION_CLASS =
  "col-start-1 row-start-2 mt-2 justify-self-stretch @2xl/page:col-start-2 @2xl/page:row-span-2 @2xl/page:row-start-1 @2xl/page:mt-0 @2xl/page:justify-self-end";
/** Card descriptions read at 16px on a phone, as body text should. */
export const ENV_CARD_DESCRIPTION_CLASS =
  "mt-1.5 max-w-prose text-pretty max-md:text-base";

/** A child of the list that does not use the columns: it spans them all. */
export const ENV_LIST_FULL_ROW_CLASS = "@2xl/page:col-span-full";

/** The column-label row over its divider; hidden while the list is narrow. */
export const ENV_LIST_HEAD_CLASS =
  "text-muted-foreground hidden border-b pb-2 text-xs font-medium @2xl/page:col-span-full @2xl/page:grid @2xl/page:grid-cols-subgrid";

/**
 * An environment variable's or secret file's read row: name, value, then
 * Reveal and copy. Shared with the rows' loading frames so the two stay one
 * shape.
 */
export const ENV_ROW_CLASS =
  "grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-x-2 gap-y-2 py-4 first:pt-0 last:pb-0 @2xl/page:col-span-full @2xl/page:grid-cols-subgrid @2xl/page:gap-y-0 @2xl/page:py-3";
/** The row's name: a line of its own while narrow, the first column after. */
export const ENV_ROW_NAME_CLASS = "col-span-2 @2xl/page:col-span-1";
/**
 * The value, in a field-shaped box the width of its column: the same box the
 * draft's value input takes in Edit, so the switch keeps every edge.
 */
export const ENV_ROW_VALUE_CLASS =
  "bg-muted/50 flex min-h-9 min-w-0 items-center rounded-md border px-3 py-1.5";
export const ENV_ROW_ACTIONS_CLASS =
  "col-start-2 row-start-2 flex flex-wrap justify-end gap-1 @2xl/page:col-start-auto @2xl/page:row-start-auto";

/**
 * An empty list's state, in the ready card and in its loading frame alike:
 * its title and line (editable cards start in edit mode with their add
 * controls in the header, w35/006).
 */
export const ENV_EMPTY_CLASS = `py-6 text-center ${ENV_LIST_FULL_ROW_CLASS}`;
export const ENV_EMPTY_TITLE_CLASS = "font-medium";
export const ENV_EMPTY_BODY_CLASS =
  "text-muted-foreground mt-1 text-sm text-pretty max-md:text-base";

/** Show more / Show less, under a compact list (w1/178). */
export const ENV_LIST_TOGGLE_CLASS = "mt-4";

/** The column labels over a list, for the read rows and their drafts alike. */
export function EnvListHead({ name, value }: { name: string; value: string }) {
  return (
    <div data-env-head="" className={ENV_LIST_HEAD_CLASS}>
      <span>{name}</span>
      <span>{value}</span>
    </div>
  );
}

/**
 * Show more / Show less under a compact list of 10 or more rows (w1/178):
 * shared by the service/group editors and a service's linked env-group tables.
 */
export function CompactListToggle({
  list,
  controlsId,
}: {
  list: CompactEnvList;
  controlsId: string;
}) {
  const { t } = useTranslations();
  if (!list.long) return null;
  return (
    <Button
      type="button"
      size="sm"
      variant="outline"
      className={ENV_LIST_TOGGLE_CLASS}
      aria-controls={controlsId}
      aria-expanded={!list.capped}
      onClick={list.toggle}
    >
      {list.capped ? <UnfoldVertical /> : <FoldVertical />}
      {t(list.capped ? "services.envShowMore" : "services.envShowLess")}
    </Button>
  );
}

/**
 * Read rows while a list loads. Each control's bar is a `data-touch-spacer`,
 * so it grows to 44 px inside a touch region as the ready control does, and
 * keeps its 32 px on a page that has none (a build source's, a group's).
 */
function EnvRowsSkeleton({
  rows,
  capped = false,
}: {
  rows: number;
  /** In Render's compact box, as a long list is (w1/178). */
  capped?: boolean;
}) {
  return (
    <div className={ENV_LIST_CLASS} aria-hidden="true">
      <div data-env-head="" className={ENV_LIST_HEAD_CLASS}>
        <Skeleton className="h-4 w-10" />
        <Skeleton className="h-4 w-12" />
      </div>
      <div
        className={cn(
          ENV_LIST_ROWS_CLASS,
          capped && ENV_LIST_ROWS_CAPPED_CLASS,
        )}
      >
        {Array.from({ length: rows }, (_, index) => (
          <div key={index} data-env-row-skeleton="" className={ENV_ROW_CLASS}>
            <Skeleton className={`h-5 w-32 ${ENV_ROW_NAME_CLASS}`} />
            <Skeleton className="h-9 w-full" />
            <div className={ENV_ROW_ACTIONS_CLASS}>
              <Skeleton data-touch-spacer="" className="h-8 w-20" />
              <Skeleton data-touch-spacer="" className="size-8" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

interface EnvEmptyCopy {
  title: string;
  body: string;
}

/**
 * An empty list's state while it loads: its title and line laid out
 * invisibly in this language, so they wrap as the ready ones will.
 */
function EnvEmptySkeleton({ title, body }: EnvEmptyCopy) {
  return (
    <div
      data-env-empty-skeleton=""
      className={ENV_LIST_CLASS}
      aria-hidden="true"
    >
      <div className={ENV_EMPTY_CLASS}>
        <p className={cn(ENV_EMPTY_TITLE_CLASS, "relative mx-auto w-fit")}>
          <ReservedText>{title}</ReservedText>
        </p>
        <p className={cn(ENV_EMPTY_BODY_CLASS, "relative mx-auto w-fit")}>
          <ReservedText>{body}</ReservedText>
        </p>
      </div>
    </div>
  );
}

/**
 * A card's list while it loads, in the shape the ready list will take: its
 * `rows` read rows; from `COMPACT_LIST_MIN_ROWS`, Render's compact box with
 * Show more under it (w1/178); with none, the empty state (w1/211, w35/006).
 * The route frames and the cards' own loading state both draw it.
 */
export function EnvListSkeleton({
  rows,
  empty,
}: {
  rows: number;
  empty: EnvEmptyCopy;
}) {
  const { t } = useTranslations();
  if (rows === 0) return <EnvEmptySkeleton {...empty} />;
  if (rows < COMPACT_LIST_MIN_ROWS) return <EnvRowsSkeleton rows={rows} />;
  return (
    <>
      <EnvRowsSkeleton rows={COMPACT_LIST_MIN_ROWS} capped />
      <span
        className={cn(ENV_LIST_TOGGLE_CLASS, "inline-flex")}
        aria-hidden="true"
      >
        <ReservedButton variant="outline" size="sm" data-touch-spacer="">
          <UnfoldVertical />
          {t("services.envShowMore")}
        </ReservedButton>
      </span>
    </>
  );
}

/**
 * The Environment Variables and Secret Files cards in a service's, build
 * source's or environment group's loading frame (w1/211, w35/006): each header
 * as the ready card lays it out in this language (its title, its description and its
 * actions: Export + Edit on non-empty/read-only variables or Export + Add
 * variable on editable empty variables; Edit beside non-empty files or Add
 * secret file + Upload files on editable empty files), then each list as
 * EnvListSkeleton draws it, from the list's own count when Apollo's cache
 * holds it (an earlier visit) and the representative count when not.
 */
export function EnvironmentCardsSkeleton({
  counts,
  copy,
  headingLevel = "h3",
}: {
  counts: { env?: number; files?: number };
  /** The editor's own `copy`. */
  copy?: EnvironmentEditorCopy;
  headingLevel?: "h2" | "h3";
}) {
  const { t } = useTranslations();
  const { canCreate } = useCapabilities();
  const words = environmentCardCopy(t, copy);
  const envRows = counts.env ?? REPRESENTATIVE_ENV_ROWS.env;
  const fileRows = counts.files ?? REPRESENTATIVE_ENV_ROWS.files;
  const action = (Icon: LucideIcon, label: string, menu = false) => (
    <ReservedButton
      key={label}
      variant="outline"
      size="sm"
      data-touch-spacer=""
    >
      <Icon />
      {label}
      {menu ? <ChevronDown /> : null}
    </ReservedButton>
  );
  const addVariableAction = (
    <div key="add-variable" className="flex">
      <ReservedButton
        variant="outline"
        size="sm"
        className="rounded-r-none"
        data-touch-spacer=""
      >
        <Plus />
        {t("services.envAddVariable")}
      </ReservedButton>
      <ReservedButton
        variant="outline"
        size="sm"
        className="rounded-l-none border-l-0 px-2"
        data-touch-spacer=""
      >
        <ChevronDown />
      </ReservedButton>
    </div>
  );
  return (
    <div className="space-y-6">
      {[
        {
          list: "env" as const,
          rows: envRows,
          title: words.envTitle,
          description: words.envDescription,
          actions: [
            action(Download, t("services.envExport"), true),
            envRows === 0 && canCreate
              ? addVariableAction
              : action(Pencil, t("services.environmentEdit")),
          ],
          empty: {
            title: words.envEmptyTitle,
            body: words.envEmptyBody,
          },
        },
        {
          list: "files" as const,
          rows: fileRows,
          title: words.secretFilesTitle,
          description: words.secretFilesDescription,
          // An editable empty Secret Files card starts directly in edit mode
          // with Add secret file and Upload files in the header (w35/006).
          actions:
            fileRows > 0
              ? [action(Pencil, t("services.environmentEdit"))]
              : canCreate
                ? [
                    action(FilePlus2, t("services.secretFileAdd")),
                    action(FileUp, t("services.secretFileUpload")),
                  ]
                : [],
          empty: {
            title: words.secretFilesEmptyTitle,
            body: words.secretFilesEmptyBody,
          },
        },
      ].map(({ list, rows, title, description, actions, empty }) => (
        <Card key={list} data-env-card-skeleton={list}>
          <CardHeader className={ENV_CARD_HEADER_CLASS}>
            <div>
              <CardTitle
                as={headingLevel}
                className="relative w-fit max-w-full"
              >
                <ReservedText>{title}</ReservedText>
              </CardTitle>
              <CardDescription
                className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
              >
                <ReservedText>{description}</ReservedText>
              </CardDescription>
            </div>
            {actions.length > 0 ? (
              <CardAction className={ENV_CARD_ACTION_CLASS}>
                <div className="flex flex-wrap gap-2 @2xl/page:justify-end">
                  {actions}
                </div>
              </CardAction>
            ) : null}
          </CardHeader>
          <CardContent>
            <EnvListSkeleton rows={rows} empty={empty} />
          </CardContent>
        </Card>
      ))}
    </div>
  );
}

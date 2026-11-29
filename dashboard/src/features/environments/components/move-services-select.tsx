import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { FolderKanban, FolderMinus } from "lucide-react";
import {
  Popover,
  PopoverAnchor,
  PopoverContent,
} from "@/common/components/ui/popover";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { RemovableChip } from "@/common/components/removable-chip";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  groupMoveCandidates,
  matchesMoveSearch,
  type MoveCandidate,
} from "@/features/environments/lib/move-candidates";
import { resourceIcon } from "@/features/projects/lib/resource-icon";

/** The environment a candidate is in; bex's project-only resources are in
 *  none, and read as the project page's Unassigned section. */
function environmentLabel(
  { environment, project }: MoveCandidate,
  t: Translate,
): string | undefined {
  if (environment) return environment.name;
  return project ? t("environments.unassignedOption") : undefined;
}

function whereFrom(candidate: MoveCandidate, t: Translate): string {
  const environment = environmentLabel(candidate, t);
  return candidate.project && environment
    ? t("environments.moveServicesFrom", {
        project: candidate.project.name,
        environment,
      })
    : t("environments.moveServicesUngrouped");
}

/**
 * The Services field of Render's Move Services modal: the chosen resources as
 * chips, each saying where it is on hover or focus, and a search over the rest,
 * listed under "Ungrouped services" and then under each project with the
 * environment each one is in. Choosing one keeps the list open. The arrow keys
 * and Enter choose from it, and Backspace in an empty search takes the last
 * chip back. A resource whose move was refused keeps its chip, marked, and
 * `describedBy` says why.
 */
export function MoveServicesSelect({
  labelId,
  searchRef,
  candidates,
  selected,
  refused,
  loading,
  describedBy,
  onChange,
}: {
  labelId: string;
  searchRef: RefObject<HTMLInputElement | null>;
  candidates: readonly MoveCandidate[];
  selected: readonly MoveCandidate[];
  /** The keys of the chosen resources whose move was refused. */
  refused: ReadonlySet<string>;
  loading: boolean;
  describedBy?: string;
  onChange: (selected: MoveCandidate[]) => void;
}) {
  const { t, i18n } = useTranslations();
  const id = useId();
  const controlRef = useRef<HTMLDivElement>(null);
  const activeRef = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [highlighted, setHighlighted] = useState(0);
  // The tint alone is too faint to show where the keys are, so they draw the
  // focus ring as well; under the pointer a ring would follow the mouse.
  const [byPointer, setByPointer] = useState(false);

  const groups = useMemo(() => {
    // Nothing can be chosen, with Enter either, before the list shows it.
    if (loading) return [];
    const chosen = new Set(selected.map(({ key }) => key));
    return groupMoveCandidates(
      candidates.filter(
        ({ key, row }) => !chosen.has(key) && matchesMoveSearch(row, query),
      ),
      i18n.language,
    );
  }, [candidates, selected, query, loading, i18n.language]);
  const options = groups.flatMap((group) => group.candidates);
  const active = options[Math.min(highlighted, options.length - 1)];
  const optionId = (candidate: MoveCandidate) => `${id}-${candidate.key}`;

  useEffect(() => {
    if (open) activeRef.current?.scrollIntoView?.({ block: "nearest" });
  }, [open, active?.key]);

  function show(next: boolean) {
    setOpen(next);
    setHighlighted(0);
    if (!next) setQuery("");
  }

  function search(text: string) {
    setQuery(text);
    setHighlighted(0);
    setOpen(true);
  }

  function choose(candidate: MoveCandidate) {
    onChange([...selected, candidate]);
    if (query) search("");
  }

  function remove(candidate: MoveCandidate) {
    onChange(selected.filter(({ key }) => key !== candidate.key));
    // Its button goes with it, so the focus goes back to the search.
    searchRef.current?.focus();
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return;
    setByPointer(false);
    switch (event.key) {
      case "ArrowDown":
      case "ArrowUp":
        event.preventDefault();
        if (!open) show(true);
        else if (active) {
          const step = event.key === "ArrowDown" ? 1 : -1;
          setHighlighted(
            (options.indexOf(active) + step + options.length) % options.length,
          );
        }
        break;
      case "Enter":
        // With the list closed, Enter submits the form.
        if (!open) break;
        event.preventDefault();
        if (active) choose(active);
        break;
      case "Backspace":
        if (query === "" && selected.length > 0) {
          onChange(selected.slice(0, -1));
        }
        break;
    }
  }

  return (
    <Popover open={open} onOpenChange={show}>
      <PopoverAnchor asChild>
        <div
          ref={controlRef}
          role="presentation"
          className="flex min-h-12 w-full cursor-text flex-wrap items-center gap-1 rounded-md border border-muted-foreground/70 bg-transparent px-2 py-1.5 text-sm shadow-xs focus-within:border-ring focus-within:ring-2 focus-within:ring-ring dark:bg-input/30"
          onMouseDown={(event) => {
            // Anywhere on the field that is not a control focuses the search.
            if (event.target !== event.currentTarget) return;
            event.preventDefault();
            searchRef.current?.focus();
            show(true);
          }}
        >
          {selected.map((candidate) => {
            const Icon = resourceIcon(candidate.row);
            return (
              <Tooltip key={candidate.key}>
                <TooltipTrigger asChild>
                  <span className="inline-flex max-w-full min-w-0">
                    <RemovableChip
                      icon={<Icon aria-hidden />}
                      className={cn(
                        "py-1",
                        refused.has(candidate.key) && "border-destructive",
                      )}
                      removeLabel={t("environments.moveServicesRemove", {
                        name: candidate.row.name,
                      })}
                      onRemove={() => remove(candidate)}
                    >
                      {candidate.row.name}
                    </RemovableChip>
                  </span>
                </TooltipTrigger>
                <TooltipContent className="max-w-64 break-words">
                  {whereFrom(candidate, t)}
                </TooltipContent>
              </Tooltip>
            );
          })}
          <input
            ref={searchRef}
            value={query}
            placeholder={
              selected.length === 0
                ? t("environments.moveServicesSearch")
                : undefined
            }
            autoComplete="off"
            role="combobox"
            aria-labelledby={labelId}
            aria-autocomplete="list"
            aria-expanded={open}
            aria-controls={`${id}-list`}
            aria-activedescendant={
              open && active ? optionId(active) : undefined
            }
            aria-invalid={selected.some(({ key }) => refused.has(key))}
            aria-describedby={describedBy}
            className="min-w-24 flex-1 bg-transparent px-1 py-0.5 text-base outline-none placeholder:text-muted-foreground md:text-sm"
            onChange={(event) => search(event.target.value)}
            onClick={() => setOpen(true)}
            onBlur={() => show(false)}
            onKeyDown={onKeyDown}
          />
        </div>
      </PopoverAnchor>
      <PopoverContent
        aria-labelledby={labelId}
        align="start"
        className="w-(--radix-popover-trigger-width) overflow-hidden p-0"
        onOpenAutoFocus={(event) => event.preventDefault()}
        // The search keeps the focus, whose loss closes the list.
        onMouseDown={(event) => event.preventDefault()}
        onInteractOutside={(event) => {
          if (controlRef.current?.contains(event.target as Node)) {
            event.preventDefault();
          }
        }}
      >
        {/* The list is the only scroller: it stops at the space Radix
            reports, less the border, when that is under 300px. */}
        <div className="max-h-[min(300px,calc(var(--radix-popover-content-available-height)-2px))] overflow-y-auto p-1">
          {loading ? (
            <LoadingOptions label={t("environments.resourcesLoading")} />
          ) : options.length === 0 ? (
            <p role="status" className="px-2 py-4 text-center text-sm">
              {query === "" || candidates.length === 0
                ? t("environments.moveServicesNone")
                : t("environments.moveServicesNoMatch", { query })}
            </p>
          ) : null}
          <div
            id={`${id}-list`}
            role="listbox"
            aria-labelledby={labelId}
            aria-multiselectable="true"
          >
            {groups.map(({ project, candidates: listed }) => (
              <OptionGroup
                key={project?.id ?? ""}
                id={`${id}-group-${project?.id ?? ""}`}
                icon={
                  project ? (
                    <FolderKanban aria-hidden />
                  ) : (
                    <FolderMinus aria-hidden />
                  )
                }
                label={
                  project?.name ??
                  t("environments.moveServicesUngroupedHeading")
                }
              >
                {listed.map((candidate) => {
                  const Icon = resourceIcon(candidate.row);
                  const isActive = candidate === active;
                  return (
                    <button
                      key={candidate.key}
                      ref={isActive ? activeRef : undefined}
                      id={optionId(candidate)}
                      type="button"
                      role="option"
                      // A chosen resource leaves the list, so none here is.
                      aria-selected={false}
                      tabIndex={-1}
                      title={candidate.row.name}
                      className={cn(
                        "flex w-full cursor-pointer items-center gap-3 rounded-sm px-2 py-2.5 text-left text-sm [&_svg]:size-4 [&_svg]:shrink-0 [&_svg]:text-muted-foreground",
                        isActive && "bg-accent text-accent-foreground",
                        isActive &&
                          !byPointer &&
                          "outline-2 -outline-offset-2 outline-ring",
                      )}
                      // A move, not an enter: the list scrolling under a
                      // still pointer must not take the highlight.
                      onMouseMove={() => {
                        setHighlighted(options.indexOf(candidate));
                        setByPointer(true);
                      }}
                      onClick={() => choose(candidate)}
                    >
                      <Icon aria-hidden />
                      <span className="min-w-0 flex-1 truncate">
                        {candidate.row.name}
                      </span>
                      <span className="max-w-[10em] shrink-0 truncate text-xs text-muted-foreground">
                        {environmentLabel(candidate, t)}
                      </span>
                    </button>
                  );
                })}
              </OptionGroup>
            ))}
          </div>
        </div>
      </PopoverContent>
    </Popover>
  );
}

function OptionGroup({
  id,
  icon,
  label,
  children,
}: {
  id: string;
  icon: ReactNode;
  label: string;
  children: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-labelledby={id}
      className="not-first:mt-1 not-first:border-t not-first:pt-1"
    >
      <div
        id={id}
        className="flex items-center gap-3 px-2 py-2 text-xs text-muted-foreground [&_svg]:size-4 [&_svg]:shrink-0"
      >
        {icon}
        <span className="min-w-0 truncate" title={label}>
          {label}
        </span>
      </div>
      {children}
    </div>
  );
}

/** Render's three rows while the resources load. */
function LoadingOptions({ label }: { label: string }) {
  return (
    <div role="status" aria-label={label}>
      {["w-24", "w-40", "w-32"].map((width) => (
        <div
          key={width}
          className="flex items-center justify-between px-2 py-2.5"
        >
          <span className="flex h-5 items-center gap-3">
            <Skeleton className="size-4" />
            <Skeleton className={cn("h-4", width)} />
          </span>
          <Skeleton className="h-4 w-20" />
        </div>
      ))}
    </div>
  );
}

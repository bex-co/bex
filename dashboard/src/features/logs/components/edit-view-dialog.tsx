import {
  createContext,
  useContext,
  useId,
  useMemo,
  useState,
  type ComponentProps,
  type KeyboardEvent,
} from "react";
import { Check, ChevronDown, Loader2, Plus, Trash2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/common/components/ui/command";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/common/components/ui/popover";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { LabelError } from "@/common/components/label-error";
import { RemovableChip } from "@/common/components/removable-chip";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import { useEnvironments } from "@/features/environments/hooks/use-environments";
import { useProjects } from "@/features/projects/hooks/use-projects";
import { useDatabases } from "@/features/databases/hooks/use-databases";
import { useKeyValues } from "@/features/keyvalue/hooks/use-key-values";
import { useServices } from "@/features/services/hooks/use-services";
import {
  isStaticSiteType,
  isWebServiceType,
} from "@/features/services/lib/service-type";
import type { SavedSearch } from "@/features/projects/hooks/use-saved-searches";
import { useSavedSearchMutations } from "@/features/projects/hooks/use-saved-search-mutations";
import { SavedSearchType } from "@/graphql/definitions";
import { RANGE_LABEL_KEYS } from "@/features/metrics/lib/range";
import { useProjectLogLabelDiscovery } from "../hooks/use-log-label-values";
import {
  VIEW_FIELD_LABEL_KEYS,
  VIEW_FIELDS_BY_TYPE,
  documentFromRows,
  canAddFilterRow,
  instanceChoiceLabel,
  newFilterRow,
  openingRows,
  rowsFromDocument,
  viewFieldIsSingle,
  viewFieldLogLabel,
  viewFieldOperators,
  viewFieldOptions,
  viewLogType,
  viewRangePresets,
  viewValueKind,
  withField,
  type ViewField,
  type ViewFilterRow,
  type ViewOperator,
} from "../lib/view-filters";

/** What the modal edits: a new view of a type, or an existing one. */
export type EditViewTarget =
  | { kind: "create"; type: SavedSearchType; name: string }
  | { kind: "edit"; view: SavedSearch };

export interface EditViewDialogProps {
  projectId: string;
  /** The region the open view's picker names (w8/427), which its value
   *  pickers read, as Render's `logValues` does; absent (New View from the
   *  sidebar), the project's first region. */
  region?: string;
  /** Null keeps the dialog closed. */
  target: EditViewTarget | null;
  onOpenChange: (open: boolean) => void;
  /** The view as saved, once Done has written it. */
  onSaved?: (view: SavedSearch) => void;
}

/**
 * Render's **Edit view** modal (w3/m507): the view's Name, its Filters as
 * rows of Field, Operator and Values with a trash button each and an add
 * button while a field is left, the notice that a change is everyone's on
 * the project, then Close and Done. A view with no rows opens on one empty
 * row, and Done saves the rows that hold a value (w2/090). New View opens
 * the same modal for the type it picked, titled "New view", and nothing is
 * created until Done; Close discards either.
 */
export function EditViewDialog({
  projectId,
  region,
  target,
  onOpenChange,
  onSaved,
}: EditViewDialogProps) {
  return (
    <ViewRegion.Provider value={region}>
      <Dialog open={target !== null} onOpenChange={onOpenChange}>
        {target ? (
          <DialogContent
            // One column no wider than the modal: a long typed value (an
            // instance id) truncates in its chip instead of widening the rows
            // past the modal's edge on a phone.
            className="grid-cols-[minmax(0,1fr)] sm:max-w-2xl"
            // Render's footer Close is the modal's close; Escape still works.
            showCloseButton={false}
          >
            <EditViewBody
              // A new target starts from its own state, never the last one's.
              key={
                target.kind === "edit" ? target.view.id : `new-${target.type}`
              }
              projectId={projectId}
              target={target}
              onClose={() => onOpenChange(false)}
              onSaved={onSaved}
            />
          </DialogContent>
        ) : null}
      </Dialog>
    </ViewRegion.Provider>
  );
}

/** The region the dialog's value pickers read (EditViewDialogProps.region). */
const ViewRegion = createContext<string | undefined>(undefined);

interface EditViewProps {
  projectId: string;
  target: EditViewTarget;
  onClose: () => void;
  onSaved?: (view: SavedSearch) => void;
}

/**
 * The modal's body once the project's environments are read, as Render's
 * opens once its project is: the rows it opens on depend on them.
 */
function EditViewBody(props: EditViewProps) {
  const { t } = useTranslations();
  const { projectId, target } = props;
  const type = target.kind === "edit" ? target.view.type : target.type;
  const stored = useMemo(
    () =>
      target.kind === "edit" ? rowsFromDocument(target.view.filters, type) : [],
    [target, type],
  );
  const choices = useValueChoices(
    projectId,
    type,
    // A metrics view's Environment names its own environment when the
    // project no longer has it; a log view's leaves the row out.
    type === SavedSearchType.Metrics
      ? stored.find((row) => row.field === "ENVIRONMENT")?.values[0]
      : undefined,
  );
  if (choices.loading) {
    return (
      <>
        <DialogHeader>
          <DialogTitle>{editViewTitle(t, target)}</DialogTitle>
        </DialogHeader>
        <div
          role="status"
          aria-label={t("common.loading")}
          className="flex justify-center py-6"
        >
          <Loader2
            aria-hidden="true"
            className="size-5 animate-spin text-muted-foreground"
          />
        </div>
      </>
    );
  }
  return (
    <EditViewForm {...props} type={type} stored={stored} choices={choices} />
  );
}

function editViewTitle(
  t: ReturnType<typeof useTranslations>["t"],
  target: EditViewTarget,
): string {
  return target.kind === "edit"
    ? t("logs.editViewTitle")
    : t("logs.newViewTitle");
}

function EditViewForm({
  projectId,
  target,
  onClose,
  onSaved,
  type,
  stored,
  choices,
}: EditViewProps & {
  type: SavedSearchType;
  stored: ViewFilterRow[];
  choices: ValueChoices;
}) {
  const { t } = useTranslations();
  const nameId = useId();
  const [name, setName] = useState(
    target.kind === "edit" ? target.view.name : target.name,
  );
  const [rows, setRows] = useState<ViewFilterRow[]>(() =>
    openingRows(
      stored,
      type,
      choices.environmentsFailed
        ? undefined
        : choices.environments.map((environment) => environment.value),
    ),
  );
  const [attempted, setAttempted] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const { create, update, busy } = useSavedSearchMutations(projectId);

  const canAdd = canAddFilterRow(type, rows);
  const saving = busy === "create" || busy === "update";

  async function done() {
    setAttempted(true);
    if (!isValidLabel(name) || saving) return;
    setFailure(null);
    const filters = documentFromRows(
      rows,
      type,
      target.kind === "edit" ? target.view.filters : undefined,
    );
    try {
      const saved =
        target.kind === "edit"
          ? await update(target.view.id, name.trim(), filters)
          : await create(type, name.trim(), filters);
      onSaved?.(saved);
      onClose();
    } catch (err) {
      setFailure(mutationErrorMessage(err, t("logs.viewSaveFailed")));
    }
  }

  const setRow = (key: string, change: (row: ViewFilterRow) => ViewFilterRow) =>
    setRows((current) =>
      current.map((row) => (row.key === key ? change(row) : row)),
    );

  return (
    <>
      <DialogHeader>
        <DialogTitle>{editViewTitle(t, target)}</DialogTitle>
      </DialogHeader>

      <div className="space-y-2">
        <Label htmlFor={nameId}>{t("logs.viewNameLabel")}</Label>
        <Input
          id={nameId}
          value={name}
          autoComplete="off"
          aria-invalid={attempted && !isValidLabel(name)}
          aria-describedby={`${nameId}-error`}
          onChange={(event) => setName(event.target.value)}
        />
        <LabelError id={`${nameId}-error`} value={name} />
        {attempted && name.trim() === "" ? (
          <p role="alert" className="text-xs text-destructive">
            {t("logs.viewNameRequired")}
          </p>
        ) : null}
      </div>

      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-sm font-medium">{t("logs.viewFiltersLabel")}</h3>
          {/* Render's add button shows while a field is left for a row. */}
          {canAdd ? (
            <Button
              type="button"
              variant="outline"
              size="icon"
              className="size-8"
              aria-label={t("logs.viewAddFilter")}
              title={t("logs.viewAddFilter")}
              onClick={() =>
                setRows((current) => {
                  const next = newFilterRow(type, current);
                  return next ? [...current, next] : current;
                })
              }
            >
              <Plus />
            </Button>
          ) : null}
        </div>
        {rows.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {type === SavedSearchType.Metrics
              ? t("logs.viewNoFiltersMetrics")
              : t("logs.viewNoFilters")}
          </p>
        ) : (
          <ul className="space-y-3">
            {rows.map((row) => (
              <FilterRow
                key={row.key}
                projectId={projectId}
                row={row}
                type={type}
                usedFields={rows
                  .filter((other) => other.key !== row.key)
                  .map((other) => other.field)}
                choices={choices}
                onChange={(change) => setRow(row.key, change)}
                onRemove={() =>
                  setRows((current) =>
                    current.filter((other) => other.key !== row.key),
                  )
                }
              />
            ))}
          </ul>
        )}
        <DialogDescription>{t("logs.viewSharedNotice")}</DialogDescription>
      </div>

      {failure ? (
        <p role="alert" className="text-sm text-destructive">
          {failure}
        </p>
      ) : null}

      <DialogFooter>
        <Button variant="outline" onClick={onClose} disabled={saving}>
          {t("logs.viewClose")}
        </Button>
        <Button onClick={() => void done()} disabled={saving}>
          {saving ? <Loader2 className="animate-spin" /> : null}
          {t("logs.viewDone")}
        </Button>
      </DialogFooter>
    </>
  );
}

interface ValueChoice {
  value: string;
  label: string;
}

interface ValueChoices {
  environments: ValueChoice[];
  resources: ValueChoice[];
  /** The environments are still being read for the first time. */
  loading: boolean;
  /** The environments could not be read: `environments` lists none. */
  environmentsFailed: boolean;
}

/**
 * The project's environments and the resources a view of this type can read
 * (Request Logs: its web services; static sites have no log), for the
 * Environment and Resource pickers. `storedEnvironment`, a metrics view's
 * own, is listed as Render's `Unknown environment` once the project no
 * longer has it.
 */
function useValueChoices(
  projectId: string,
  type: SavedSearchType,
  storedEnvironment: string | undefined,
): ValueChoices {
  const { t } = useTranslations();
  const {
    environments,
    loading,
    error: environmentsError,
  } = useEnvironments(projectId, { poll: false });
  const { projects } = useProjects({ poll: false });
  // The modal's own one-off reads: the page already follows the project.
  const { services } = useServices({ poll: false });
  const { databases } = useDatabases({ poll: false });
  const { keyValues } = useKeyValues({ poll: false });
  const project = projects.find((p) => p.id === projectId);
  return useMemo(() => {
    const members = new Set([
      ...(project?.serviceIds ?? []),
      ...(project?.databaseIds ?? []),
      ...(project?.keyValueIds ?? []),
    ]);
    // A Service Metrics view has no Resource field (w2/m854).
    const requestsOnly = type === SavedSearchType.RequestLogs;
    const resources: ValueChoice[] = [
      ...services
        .filter((s) => members.has(s.id) && !isStaticSiteType(s.type))
        .filter((s) => !requestsOnly || isWebServiceType(s.type))
        .map((s) => ({ value: s.id, label: s.name })),
      ...(requestsOnly
        ? []
        : [...databases, ...keyValues]
            .filter((d) => members.has(d.id))
            .map((d) => ({ value: d.id, label: d.name }))),
    ];
    const gone =
      storedEnvironment !== undefined &&
      !environments.some((e) => e.id === storedEnvironment);
    return {
      environments: [
        ...environments.map((e) => ({ value: e.id, label: e.name })),
        ...(gone
          ? [
              {
                value: storedEnvironment,
                label: t("logs.viewUnknownEnvironment"),
              },
            ]
          : []),
      ],
      resources,
      loading,
      environmentsFailed: environmentsError !== undefined,
    };
  }, [
    environments,
    loading,
    environmentsError,
    storedEnvironment,
    project,
    services,
    databases,
    keyValues,
    type,
    t,
  ]);
}

function FilterRow({
  projectId,
  row,
  type,
  usedFields,
  choices,
  onChange,
  onRemove,
}: {
  projectId: string;
  row: ViewFilterRow;
  type: SavedSearchType;
  usedFields: ViewField[];
  choices: ValueChoices;
  onChange: (change: (row: ViewFilterRow) => ViewFilterRow) => void;
  onRemove: () => void;
}) {
  const { t } = useTranslations();
  const fieldLabel = t(VIEW_FIELD_LABEL_KEYS[row.field]);
  const fields = VIEW_FIELDS_BY_TYPE[type].filter(
    (field) => field === row.field || !usedFields.includes(field),
  );
  const operators = viewFieldOperators(row.field, type);
  return (
    <li className="flex flex-wrap items-start gap-2">
      <Select
        value={row.field}
        onValueChange={(field) =>
          onChange((current) => withField(current, field as ViewField, type))
        }
      >
        <SelectTrigger
          className="w-44 max-sm:flex-1"
          aria-label={t("logs.viewFilterField")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {fields.map((field) => (
            <SelectItem key={field} value={field}>
              {t(VIEW_FIELD_LABEL_KEYS[field])}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <Select
        value={row.operator}
        disabled={operators.length < 2}
        onValueChange={(operator) =>
          onChange((current) => ({
            ...current,
            operator: operator as ViewOperator,
          }))
        }
      >
        <SelectTrigger
          className="w-36 max-sm:flex-1"
          aria-label={t("logs.viewFilterOperator")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {operators.map((operator) => (
            <SelectItem key={operator} value={operator}>
              {operatorLabel(t, operator, viewFieldIsSingle(row.field))}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <div className="min-w-48 flex-1">
        <ValuesPicker
          projectId={projectId}
          row={row}
          type={type}
          choices={choices}
          label={t("logs.viewFilterValuesFor", { field: fieldLabel })}
          onValues={(values) => onChange((current) => ({ ...current, values }))}
        />
      </div>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className="size-9 shrink-0"
        aria-label={t("logs.viewRemoveFilter", { field: fieldLabel })}
        title={t("logs.viewRemoveFilter", { field: fieldLabel })}
        onClick={onRemove}
      >
        <Trash2 />
      </Button>
    </li>
  );
}

function operatorLabel(
  t: ReturnType<typeof useTranslations>["t"],
  operator: ViewOperator,
  single: boolean,
): string {
  if (operator === "CONTAINS") return t("logs.viewOperatorContains");
  if (operator === "IS_NOT") return t("logs.viewOperatorIsNotOneOf");
  return single ? t("logs.viewOperatorIs") : t("logs.viewOperatorIsOneOf");
}

/**
 * The options plus any stored value they no longer list (a deleted resource,
 * or an environment while the project's could not be read), shown as itself
 * rather than read as unset, as Render's pickers show a value they do not
 * list.
 */
function withStale(options: ValueChoice[], values: string[]): ValueChoice[] {
  const stale = values.filter((v) => !options.some((o) => o.value === v));
  return stale.length === 0
    ? options
    : [...options, ...stale.map((v) => ({ value: v, label: v }))];
}

function ValuesPicker({
  projectId,
  row,
  type,
  choices,
  label,
  onValues,
}: {
  projectId: string;
  row: ViewFilterRow;
  type: SavedSearchType;
  choices: ValueChoices;
  label: string;
  onValues: (values: string[]) => void;
}) {
  const { t } = useTranslations();
  const kind = viewValueKind(row.field);
  // An `options` or `choice` field's fixed values, by their labels.
  const fixedOptions: ValueChoice[] = viewFieldOptions(row.field).map(
    ({ value, labelKey }) => ({ value, label: labelKey ? t(labelKey) : value }),
  );

  if (kind === "environment" || kind === "timeRange" || kind === "choice") {
    // A log view's Time Range lists Render's log ranges (w3/100); a metrics
    // view keeps Metrics' ladder.
    const options: ValueChoice[] =
      kind === "environment"
        ? choices.environments
        : kind === "choice"
          ? fixedOptions
          : viewRangePresets(type).map((preset) => ({
              value: preset.id,
              label: t(RANGE_LABEL_KEYS[preset.id]),
            }));
    const current = row.values[0];
    const shown = withStale(options, row.values);
    return (
      <Select
        value={current ?? ""}
        onValueChange={(value) => onValues([value])}
      >
        <SelectTrigger className="w-full" aria-label={label}>
          <SelectValue placeholder={t("logs.viewValuesPlaceholder")} />
        </SelectTrigger>
        <SelectContent>
          {shown.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  }

  if (kind === "resource" || kind === "options") {
    const options: ValueChoice[] =
      kind === "resource" ? choices.resources : fixedOptions;
    const shown = withStale(options, row.values);
    const labelOf = (value: string) =>
      shown.find((o) => o.value === value)?.label ?? value;
    return (
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <ValuesTrigger chosen={row.values.map(labelOf)} aria-label={label} />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="max-h-72 overflow-y-auto">
          {shown.length === 0 ? (
            <p className="px-2 py-1.5 text-sm text-muted-foreground">
              {t("logs.viewNoResources")}
            </p>
          ) : (
            shown.map((option) => (
              <DropdownMenuCheckboxItem
                key={option.value}
                checked={row.values.includes(option.value)}
                // A multi-select: the menu stays open between picks.
                onSelect={(event) => event.preventDefault()}
                onCheckedChange={(checked) =>
                  onValues(
                    checked
                      ? [...row.values, option.value]
                      : row.values.filter((v) => v !== option.value),
                  )
                }
              >
                {option.label}
              </DropdownMenuCheckboxItem>
            ))
          )}
        </DropdownMenuContent>
      </DropdownMenu>
    );
  }

  const logLabel = viewFieldLogLabel(row.field);
  if (kind === "discovered" && logLabel) {
    return (
      <DiscoveredValues
        projectId={projectId}
        logLabel={logLabel}
        logType={viewLogType(type)}
        values={row.values}
        labelOf={
          row.field === "INSTANCE"
            ? (value) => instanceChoiceLabel(value, choices.resources)
            : (value) => value
        }
        label={label}
        onValues={onValues}
      />
    );
  }

  return <TypedValues values={row.values} label={label} onValues={onValues} />;
}

/**
 * A many-value picker's trigger: the chosen values' names, or the
 * placeholder. The menu or popover trigger it sits in passes its props on.
 */
function ValuesTrigger({
  chosen,
  ...props
}: { chosen: string[] } & ComponentProps<typeof Button>) {
  const { t } = useTranslations();
  return (
    <Button
      type="button"
      variant="outline"
      className="w-full justify-between font-normal"
      {...props}
    >
      <span
        className={
          chosen.length > 0
            ? "min-w-0 truncate"
            : "min-w-0 truncate text-muted-foreground"
        }
      >
        {chosen.length > 0
          ? chosen.join(", ")
          : t("logs.viewValuesPlaceholder")}
      </span>
      <ChevronDown className="opacity-50" />
    </Button>
  );
}

/**
 * Values picked from what the project's logs hold (w3/079, w3/084), as
 * Render's editor lists `logValues` for Level, Instance, Method, Status Code,
 * Host and Path: the label's values across the view's resources, read once
 * the row shows, many at a time. The search box narrows the list, and a value
 * the logs do not hold (an instance that has gone, a status class such as
 * `5xx`, a path not yet requested) is added as typed.
 */
function DiscoveredValues({
  projectId,
  logLabel,
  logType,
  values,
  labelOf,
  label,
  onValues,
}: {
  projectId: string;
  logLabel: string;
  logType: string;
  values: string[];
  /** How a value reads in the list and on the trigger. */
  labelOf: (value: string) => string;
  label: string;
  onValues: (values: string[]) => void;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const discovery = useProjectLogLabelDiscovery(
    projectId,
    logLabel,
    logType,
    useContext(ViewRegion),
  );
  // A chosen value the logs no longer hold stays listed, so it can be
  // unchecked.
  const options = [
    ...discovery.values,
    ...values.filter((v) => !discovery.values.includes(v)),
  ];
  const typed = draft.trim();
  const needle = typed.toLowerCase();
  const shown = needle
    ? options.filter(
        (v) =>
          v.toLowerCase().includes(needle) ||
          labelOf(v).toLowerCase().includes(needle),
      )
    : options;
  const canAdd = typed !== "" && !options.includes(typed);
  const toggle = (value: string) =>
    onValues(
      values.includes(value)
        ? values.filter((v) => v !== value)
        : [...values, value],
    );
  const status =
    discovery.status === "loading"
      ? t("logs.viewValuesLoading")
      : discovery.status === "failed"
        ? t("logs.viewValuesUnavailable")
        : discovery.values.length === 0
          ? t("logs.viewValuesNoneSeen")
          : null;

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next) setDraft("");
      }}
    >
      <PopoverTrigger asChild>
        <ValuesTrigger chosen={values.map(labelOf)} aria-label={label} />
      </PopoverTrigger>
      <PopoverContent
        align="start"
        aria-label={label}
        className="w-(--radix-popover-trigger-width) min-w-64 p-0"
      >
        <Command shouldFilter={false} label={label}>
          <CommandInput
            value={draft}
            onValueChange={setDraft}
            placeholder={t("logs.viewValueSearch")}
          />
          {status ? (
            <p
              role="status"
              className="px-3 pt-2 text-sm text-muted-foreground"
            >
              {status}
            </p>
          ) : null}
          <CommandList label={label}>
            <CommandGroup>
              {shown.map((value) => {
                const checked = values.includes(value);
                return (
                  <CommandItem
                    key={value}
                    value={value}
                    title={value}
                    aria-checked={checked}
                    onSelect={() => toggle(value)}
                  >
                    <Check className={checked ? undefined : "invisible"} />
                    <span className="min-w-0 truncate">{labelOf(value)}</span>
                  </CommandItem>
                );
              })}
              {canAdd ? (
                <CommandItem
                  // Not a value: the typed text is what it adds.
                  value={"\u0000add"}
                  onSelect={() => {
                    onValues([...values, typed]);
                    setDraft("");
                  }}
                >
                  <Plus />
                  <span className="min-w-0 truncate">
                    {t("logs.viewValueAdd", { value: typed })}
                  </span>
                </CommandItem>
              ) : null}
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}

/**
 * Values that are typed rather than picked (Text Search's terms): Enter or a
 * comma adds the text as a value, each value a chip with its own remove
 * button.
 */
function TypedValues({
  values,
  label,
  onValues,
}: {
  values: string[];
  label: string;
  onValues: (values: string[]) => void;
}) {
  const { t } = useTranslations();
  const [draft, setDraft] = useState("");
  const commit = () => {
    const value = draft.trim();
    if (value !== "" && !values.includes(value)) onValues([...values, value]);
    setDraft("");
  };
  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === "Enter" || event.key === ",") {
      event.preventDefault();
      commit();
    } else if (event.key === "Backspace" && draft === "" && values.length > 0) {
      onValues(values.slice(0, -1));
    }
  };
  return (
    <div className="space-y-2">
      <Input
        value={draft}
        aria-label={label}
        placeholder={t("logs.viewValueTypeHint")}
        autoComplete="off"
        onChange={(event) => setDraft(event.target.value)}
        onKeyDown={onKeyDown}
        onBlur={commit}
      />
      {values.length > 0 ? (
        <div className="flex flex-wrap gap-1.5">
          {values.map((value) => (
            <RemovableChip
              key={value}
              className="font-mono"
              removeLabel={t("logs.viewValueRemove", { value })}
              onRemove={() => onValues(values.filter((v) => v !== value))}
            >
              {value}
            </RemovableChip>
          ))}
        </div>
      ) : null}
    </div>
  );
}

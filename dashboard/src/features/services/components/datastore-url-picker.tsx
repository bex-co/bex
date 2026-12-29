import { useMemo, useState } from "react";
import { useApolloClient } from "@apollo/client/react";
import { toast } from "sonner";
import {
  ArrowLeft,
  Database,
  FolderKanban,
  KeyRound,
  Layers,
  Loader2,
  Search,
  X,
} from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { Button } from "@/common/components/ui/button";
import {
  Command,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/common/components/ui/command";
import { PopoverContent } from "@/common/components/ui/popover";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { ENVIRONMENTS_DOCS_URL } from "@/features/environments/lib/settings";
import {
  readDatastoreUrl,
  useDatastoreUrlSources,
} from "@/features/services/hooks/use-datastore-url";
import {
  datastoreUrlKey,
  datastoreUrlOptions,
  groupDatastoreOptions,
  type DatastoreOption,
  type DatastoreUrlScope,
} from "@/features/services/lib/datastore-url";

/**
 * Render's Datastore URL picker (w4/m1190): what Add variable's menu turns
 * into once Datastore URL is chosen, inside the Popover the menu's split
 * button anchors. "Select a datastore", a search over each datastore's name,
 * environment and project, and the workspace's Postgres (read replicas
 * included) and Key Value instances this member may read, under Render's two
 * groups. Choosing one reads its URL once, through the audited connection-info
 * read, and hands the editor its `DATABASE_URL` or `REDIS_URL` row; no link is
 * kept.
 */
export function DatastoreUrlPicker({
  scope,
  onBack,
  onClose,
  onChoose,
}: {
  scope: DatastoreUrlScope;
  /** Back to Add variable's menu. */
  onBack: () => void;
  onClose: () => void;
  onChoose: (key: string, value: string) => void;
}) {
  const { t } = useTranslations();
  const label = t("services.envDatastoreSelect");
  return (
    <PopoverContent
      align="end"
      aria-label={label}
      // Render's `w-[calc(100vw-6rem)] max-w-[500px]`, inside the page's
      // 16px gutters on a phone.
      className="w-[calc(100vw-2rem)] max-w-[500px] p-0"
    >
      <div className="flex justify-between px-3 pt-3">
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t("services.envDatastoreBack")}
          onClick={onBack}
        >
          <ArrowLeft />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          aria-label={t("common.close")}
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      <p className="px-5 pt-1 pb-2 font-mono text-[11px] tracking-wide text-muted-foreground uppercase">
        {label}
      </p>
      <DatastoreSearch scope={scope} onChosen={onClose} onChoose={onChoose} />
    </PopoverContent>
  );
}

function DatastoreSearch({
  scope,
  onChosen,
  onChoose,
}: {
  scope: DatastoreUrlScope;
  onChosen: () => void;
  onChoose: (key: string, value: string) => void;
}) {
  const { t } = useTranslations();
  const client = useApolloClient();
  const { canViewSensitive, canManage } = useCapabilities();
  const { data, loading } = useDatastoreUrlSources(scope.ownerId);
  const [query, setQuery] = useState("");
  const [reading, setReading] = useState<string | null>(null);
  const options = useMemo(
    () =>
      data
        ? datastoreUrlOptions(data, scope, { canViewSensitive, canManage })
        : [],
    [data, scope, canViewSensitive, canManage],
  );
  const groups = useMemo(
    () => groupDatastoreOptions(options, query),
    [options, query],
  );
  const empty = groups.internal.length + groups.external.length === 0;

  async function choose(option: DatastoreOption) {
    if (reading) return;
    setReading(option.id);
    // A failed read still adds the row, without a value, as Render's does.
    let value = "";
    try {
      value = await readDatastoreUrl(client, option);
    } catch (err) {
      toast.error(
        isAdminOnlyRefusal(err)
          ? t("capabilities.actionAdminOnly")
          : t("services.envDatastoreUrlError"),
      );
    }
    setReading(null);
    onChoose(datastoreUrlKey(option.kind), value);
    onChosen();
  }

  const group = (heading: string, members: DatastoreOption[]) =>
    members.length > 0 ? (
      <CommandGroup
        heading={heading}
        className="[&_[cmdk-group-heading]]:text-sm [&_[cmdk-group-heading]]:font-semibold [&_[cmdk-group-heading]]:text-foreground"
      >
        {members.map((option) => (
          <CommandItem
            key={option.id}
            value={option.id}
            disabled={reading != null}
            onSelect={() => void choose(option)}
          >
            <DatastoreRow option={option} reading={reading === option.id} />
          </CommandItem>
        ))}
      </CommandGroup>
    ) : null;

  return (
    <Command
      shouldFilter={false}
      label={t("services.envDatastoreSearchLabel")}
      className="rounded-t-none"
    >
      <CommandInput
        placeholder={t("services.envDatastoreSearchPlaceholder")}
        value={query}
        onValueChange={setQuery}
      />
      <CommandList
        label={t("services.envDatastoreSelect")}
        className="max-h-[min(300px,50vh)] p-1"
      >
        {loading ? (
          <p
            role="status"
            className="flex flex-col items-center gap-3 px-2 py-6 text-sm font-medium"
          >
            <Loader2 aria-hidden="true" className="size-5 animate-spin" />
            {t("services.envDatastoreSearching")}
          </p>
        ) : empty ? (
          <DatastoreEmpty query={query} />
        ) : (
          <>
            {group(t("services.envDatastoreSameDataCenter"), groups.internal)}
            {group(t("services.envDatastoreOtherDataCenter"), groups.external)}
          </>
        )}
      </CommandList>
    </Command>
  );
}

/** Render's row: the kind's icon and name, then project / environment. */
function DatastoreRow({
  option,
  reading,
}: {
  option: DatastoreOption;
  reading: boolean;
}) {
  const { t } = useTranslations();
  const Icon = reading
    ? Loader2
    : option.kind === "keyvalue"
      ? KeyRound
      : Database;
  return (
    <span className="flex w-full min-w-0 items-center gap-4 text-sm">
      <span className="flex w-1/2 min-w-0 items-center gap-1.5">
        <Icon
          aria-hidden="true"
          className={reading ? "animate-spin" : undefined}
        />
        <span className="truncate">{shownName(option.name, option.id)}</span>
      </span>
      <span className="flex w-1/2 min-w-0 items-center gap-1.5 text-muted-foreground">
        {option.environmentName != null ? (
          <>
            <FolderKanban aria-hidden="true" className="size-3!" />
            <span className="truncate">{option.projectName}</span>
            <span>/</span>
            <Layers aria-hidden="true" className="size-3!" />
            <span className="truncate">{option.environmentName}</span>
          </>
        ) : (
          <span className="truncate">
            {t("services.envDatastoreUngrouped")}
          </span>
        )}
      </span>
    </span>
  );
}

/** Render's empty state, with bex's projects page for Render's. */
function DatastoreEmpty({ query }: { query: string }) {
  const { t } = useTranslations();
  const docsLink = (key: Parameters<typeof t>[0]) => (
    <a
      href={ENVIRONMENTS_DOCS_URL}
      target="_blank"
      rel="noreferrer"
      className="underline underline-offset-2"
    >
      {t(key)}
    </a>
  );
  return (
    <div className="flex flex-col items-center gap-4 px-2 py-4 text-sm">
      <span className="rounded-md border p-2">
        <Search aria-hidden="true" className="size-4" />
      </span>
      <div className="w-full max-w-md space-y-2">
        {/* Render's `e&&e!==""`: a query of spaces alone is named too. */}
        {query ? (
          <p className="truncate text-center font-semibold">
            {t("services.envDatastoreNoResults", { query })}
          </p>
        ) : null}
        <p>{t("services.envDatastoreMightBe")}</p>
        <ul className="list-disc space-y-1 pl-4">
          <li>{t("services.envDatastoreSuspended")}</li>
          <li>
            {withNodes(
              {
                isolated: docsLink("services.envDatastoreIsolated"),
                protected: docsLink("services.envDatastoreProtected"),
              },
              (values) => t("services.envDatastoreRestricted", values),
            )}
          </li>
        </ul>
      </div>
    </div>
  );
}

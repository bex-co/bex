import { useCallback, useEffect, useState } from "react";
import { useInstanceTypes } from "@/features/services/hooks/use-instance-types";
import { offeredInstanceTypes } from "@/features/services/lib/instance-type";
import { useBuildRuntimeFields } from "@/features/services/hooks/use-build-runtime-fields";
import {
  defaultStartCommand,
  useBuildSources,
} from "@/features/services/hooks/use-build-sources";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";
import { useServiceNameDraft } from "@/features/services/hooks/use-service-name-draft";
import { useSourceBranchAndFolder } from "@/features/services/hooks/use-source-branch";
import { useRepoRuntimeDetection } from "@/features/services/hooks/use-repo-runtime-detection";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import {
  DEFAULT_SERVICE_TYPE,
  type NewServiceSearch,
  type ServiceType,
} from "@/features/services/lib/create-context";
import type {
  DiskDraft,
  NewServiceForm,
} from "@/features/services/lib/create-service-input";
import { diskAllowed } from "@/features/services/lib/disk";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { linkableEnvGroupIds } from "@/features/services/lib/create-env-groups";
import type {
  EnvVarEntry,
  SecretFileEntry,
} from "@/features/services/hooks/use-create-service";

/** What the form creates, and from what. */
interface SourceFields extends FormSource {
  serviceType: ServiceType;
  image: string;
  buildSourceId: string;
}

/** The plain fields below the source — those with no rule beyond "hold a value
 *  for this repository". */
interface PlainFields {
  imageCommand: string;
  buildSourceStartCommand: string;
  buildSourceDockerCommand: string;
  registryCredentialId: string;
  dockerContext: string;
  planOverride: string | null;
  autoDeploy: boolean;
  schedule: string;
  command: string;
  publishPath: string;
  staticBuildCommand: string;
  buildFilterPaths: string[];
  buildFilterIgnored: string[];
  healthCheckPath: string;
  preDeployCommand: string;
  disk: DiskDraft | null;
  envGroups: string[];
  envVars: EnvVarEntry[];
  secretFiles: SecretFileEntry[];
  projectId: string | null;
  environmentId: string | null;
}

/**
 * All create-form state behind one value and two setters: `setSource` for what
 * the service is made from, `set` for its settings.
 *
 * Every setting belongs to the chosen repository (useRepoField), so another one
 * starts them all afresh, as Render's form does (w3-routine/332). The coupled
 * subsets keep their own hooks — the four build fields bound by the runtime
 * rule (useBuildRuntimeFields), the name/availability/suggestion chain
 * (useServiceNameDraft), and the branch and folder a link can name
 * (useSourceBranchAndFolder) — and this composes them into the single
 * `NewServiceForm` the submit rules read, so the page holds no field state.
 */
export function useNewServiceForm(search: NewServiceSearch) {
  const catalog = useInstanceTypes();
  const { instanceTypes } = catalog;
  const initialType = search.type ?? DEFAULT_SERVICE_TYPE;
  const [source, setSourceFields] = useState<SourceFields>({
    serviceType: initialType,
    tab: "github",
    selectedRepo: null,
    gitUrl: "",
    image: "",
    buildSourceId: "",
  });
  const setSource = useCallback(
    (patch: Partial<SourceFields>) =>
      setSourceFields((current) => ({ ...current, ...patch })),
    [],
  );

  const [start] = useState<PlainFields>(() => ({
    imageCommand: "",
    buildSourceStartCommand: "",
    buildSourceDockerCommand: "",
    registryCredentialId: "",
    dockerContext: "",
    planOverride: null,
    autoDeploy: true,
    // Pre-fill a valid default when the wizard opens on a cron job (New → Cron
    // Job deep-links ?type=cron_job), matching Render's cron form. Harmless for
    // other types, which never read schedule.
    schedule: initialType === "cron_job" ? "*/5 * * * *" : "",
    command: "",
    publishPath: "",
    staticBuildCommand: "",
    buildFilterPaths: [],
    buildFilterIgnored: [],
    healthCheckPath: "",
    preDeployCommand: "",
    disk: null,
    envGroups: [],
    envVars: [],
    secretFiles: [],
    projectId: search.projectId ?? null,
    environmentId: search.environmentId ?? null,
  }));
  const { value: fields, update } = useRepoField(source, { start });
  const set = useCallback(
    (
      patch:
        Partial<PlainFields> | ((current: PlainFields) => Partial<PlainFields>),
    ) =>
      update((current) => ({
        ...current,
        ...(typeof patch === "function" ? patch(current) : patch),
      })),
    [update],
  );
  const build = useBuildRuntimeFields(source);

  const buildSourcesState = useBuildSources(
    source.serviceType !== "static_site" && source.tab === "build-source",
  );
  const selectedBuildSource =
    buildSourcesState.sources.find((s) => s.id === source.buildSourceId) ??
    null;

  const forCronJob = source.serviceType === "cron_job";
  const selectBuildSource = useCallback(
    (id: string) => {
      setSource({ buildSourceId: id });
      const next = buildSourcesState.sources.find((s) => s.id === id);
      if (!next?.nativeRuntime) return;
      const fallback = defaultStartCommand(next);
      set((current) => {
        const patch: Partial<PlainFields> = {};
        if (!current.buildSourceStartCommand.trim()) {
          patch.buildSourceStartCommand = fallback;
        }
        if (forCronJob && !current.command.trim()) patch.command = fallback;
        return patch;
      });
    },
    [buildSourcesState.sources, forCronJob, set, setSource],
  );

  const name = useServiceNameDraft({
    tab: source.tab,
    selectedRepo: source.selectedRepo,
    gitUrl: source.gitUrl,
    image: source.image,
    selectedBuildSource,
  });

  const { branch, setBranch, rootDir, setRootDir, fillFromPage } =
    useSourceBranchAndFolder(source);

  const pickedRepo = source.tab === "github" ? source.selectedRepo : null;
  const detectedRuntime = useRepoRuntimeDetection({
    repo: pickedRepo?.htmlUrl ?? null,
    branch,
    rootDir,
  });
  const pickedUrl = pickedRepo?.cloneUrl;
  const { fillRuntime } = build;
  useEffect(() => {
    if (pickedUrl && detectedRuntime) fillRuntime(pickedUrl, detectedRuntime);
  }, [pickedUrl, detectedRuntime, fillRuntime]);

  // Paid-only types (workers, private services, cron jobs; ADR030 §7) are not offered Free,
  // so the plan grid renders the filtered catalog, the default is its first
  // (cheapest paid) tier, and a Free selection made under another service type
  // never survives a switch into a paid-only-type submission — an override the current
  // type is not offered falls back to the default.
  // A paused tier (w2/m250) stays in the grid, disabled, but is never the
  // default nor a surviving override, so the form never submits it.
  const offeredTypes = offeredInstanceTypes(source.serviceType, instanceTypes);
  const selectableTypes = offeredTypes.filter((it) => it.available);
  const planOverride =
    fields.planOverride != null &&
    selectableTypes.some((it) => it.id === fields.planOverride)
      ? fields.planOverride
      : null;

  const form: NewServiceForm = {
    ...source,
    ...fields,
    branch,
    rootDir,
    selectedBuildSource,
    name: name.name,
    runtime: build.runtime,
    buildCommand: build.buildCommand,
    startCommand: build.startCommand,
    dockerfilePath: build.dockerfilePath,
    plan: planOverride ?? selectableTypes[0]?.id ?? "",
  };

  // Render's create form drops a drafted disk once the service can no longer
  // have one (a cron job, a static site, Free): choosing a paid plan again
  // offers Add Disk afresh rather than bringing the old draft back.
  if (fields.disk !== null && !diskAllowed(form.serviceType, form.plan)) {
    set({ disk: null });
  }

  // The workspace's groups, for Linked Environment Groups (w4/731): read once
  // with the page, so the Advanced card opens on them, and again whenever a
  // picker opens, as Render's does.
  const envGroups = useEnvGroups({ poll: false });
  // A group the chosen Environment cannot link (another Environment's, or
  // one since deleted) leaves the draft, so Deploy never sends a link
  // bex-api refuses; only a settled read decides it.
  if (fields.envGroups.length > 0 && !envGroups.loading && !envGroups.error) {
    const linkable = linkableEnvGroupIds(
      envGroups.groups,
      fields.environmentId,
    );
    const kept = fields.envGroups.filter((id) => linkable.has(id));
    if (kept.length !== fields.envGroups.length) set({ envGroups: kept });
  }

  // Switching source tab abandons the repository picked on the previous one.
  const setTab = useCallback(
    (tab: SourceTab) => setSource({ tab, selectedRepo: null }),
    [setSource],
  );

  // A static site builds from a Git repo (ADR029, ADR097) — it has no image
  // or Build Source, so arriving on Static Site from either tab moves the
  // selection back to GitHub exactly as a manual tab switch would.
  const setServiceType = useCallback(
    (serviceType: ServiceType) =>
      setSourceFields((current) =>
        serviceType === "static_site" &&
        (current.tab === "image" || current.tab === "build-source")
          ? { ...current, serviceType, tab: "github", selectedRepo: null }
          : { ...current, serviceType },
      ),
    [],
  );

  return {
    form,
    set,
    setSource,
    setBranch,
    setRootDir,
    fillFromPage,
    setTab,
    setServiceType,
    selectBuildSource,
    buildSources: buildSourcesState,
    build,
    name,
    instanceTypes: offeredTypes,
    envGroups,
    /** The plan catalog's read state, so the page can tell pending from a
     *  settled failure and retry it in place (w4/m218). */
    catalog: {
      loading: catalog.loading,
      error: catalog.error,
      retry: catalog.retry,
      retrying: catalog.retrying,
    },
  };
}

import {
  graphQLErrorExtensions,
  refusalReason,
} from "@/common/lib/graphql-error";
import { isValidDockerImageRef } from "@/common/lib/utils/docker-image";
import { isValidGitUrl, parseGitHubPage } from "@/common/lib/utils/git-url";
import { isValidLabel } from "@/common/lib/utils/resource-label";
import {
  buildFilterPatternError,
  relativePathError,
  rootDirError,
} from "@/features/services/lib/build-settings-validation";
import {
  firstBlankEnvRow,
  submittableEnvVars,
  submittableSecretFiles,
} from "@/features/services/lib/create-service-input";
import {
  envValueError,
  isValidEnvKey,
  isValidSecretFileName,
  repeatedRows,
  secretFilesOverLimit,
} from "@/features/services/lib/environment-draft";
import type {
  EnvVarEntry,
  SecretFileEntry,
} from "@/features/services/hooks/use-create-service";
import type { RepoView } from "@/features/services/hooks/use-repos";
import type { GitRuntime } from "@/features/services/lib/runtime";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import type { BuildSourcePartiallyLinked } from "@/features/build-sources/types";
import type { CreateBuildSourceMutationVariables } from "@/graphql/definitions";

export const BUILD_SOURCE_NAME_TAKEN_CODE = "BUILD_SOURCE_NAME_TAKEN";
export const BUILD_SOURCE_PARTIALLY_LINKED_CODE =
  "BUILD_SOURCE_PARTIALLY_LINKED";

/** Source tab for `/build-sources/new` (GitHub repo, Public Git URL, or Docker image). */
export type BuildSourceCreateTab = Exclude<SourceTab, "build-source">;

export interface CreateBuildSourceFormState {
  tab: BuildSourceCreateTab;
  selectedRepo: RepoView | null;
  gitUrl: string;
  imageUrl: string;
  imageRegistryCredentialId: string;
  name: string;
  projectId: string | null;
  runtime: GitRuntime;
  branch: string;
  buildCommand: string;
  rootDir: string;
  dockerfilePath: string;
  dockerContext: string;
  gitRegistryCredentialId: string;
  buildFilterPaths: string[];
  buildFilterIgnored: string[];
  envVars: EnvVarEntry[];
  secretFiles: SecretFileEntry[];
  envGroupIds: string[];
  serviceIds: string[];
}

export function isGitCreateTab(tab: BuildSourceCreateTab): boolean {
  return tab === "github" || tab === "git";
}

export function isBuildSourceSourceChosen(
  form: CreateBuildSourceFormState,
): boolean {
  if (form.tab === "github") return form.selectedRepo !== null;
  if (form.tab === "git") {
    const trimmed = form.gitUrl.trim();
    if (!trimmed) return false;
    const page = parseGitHubPage(trimmed);
    return isValidGitUrl(trimmed) && page?.file !== true;
  }
  return (
    form.imageUrl.trim() !== "" && isValidDockerImageRef(form.imageUrl.trim())
  );
}

export interface CreateBuildSourceFieldErrors {
  rootDir: string | null;
  dockerfilePath: string | null;
  dockerContext: string | null;
  buildFilter: boolean;
  envVarsInvalid: boolean;
  secretFilesInvalid: boolean;
  secretFilesLimit: boolean;
}

export function getCreateBuildSourceFieldErrors(
  form: CreateBuildSourceFormState,
): CreateBuildSourceFieldErrors {
  if (!isGitCreateTab(form.tab)) {
    return {
      rootDir: null,
      dockerfilePath: null,
      dockerContext: null,
      buildFilter: false,
      envVarsInvalid: false,
      secretFilesInvalid: false,
      secretFilesLimit: false,
    };
  }
  const isDocker = form.runtime === "docker";
  const rootDir = form.rootDir.trim() ? rootDirError(form.rootDir) : null;
  const dockerfilePath =
    isDocker && form.dockerfilePath.trim()
      ? relativePathError(form.dockerfilePath)
      : null;
  const dockerContext =
    isDocker && form.dockerContext.trim()
      ? relativePathError(form.dockerContext)
      : null;
  const buildFilter = [
    ...form.buildFilterPaths,
    ...form.buildFilterIgnored,
  ].some((p) => p.trim() !== "" && buildFilterPatternError(p) !== null);
  const envRepeats = repeatedRows(form.envVars, (r) => r.key);
  const envVarsInvalid = form.envVars.some((r) => {
    if (r.key === "" && r.value === "") return false;
    if (r.key === "" || !isValidEnvKey(r.key)) return true;
    if (envRepeats.has(r)) return true;
    return envValueError(r.key, r.value) !== null;
  });
  const fileRepeats = repeatedRows(form.secretFiles, (r) => r.name);
  const secretFilesInvalid = form.secretFiles.some((r) => {
    if (r.name === "" && r.content === "") return false;
    if (r.name === "" || !isValidSecretFileName(r.name)) return true;
    return fileRepeats.has(r);
  });
  const secretFilesLimit = secretFilesOverLimit(
    submittableSecretFiles(form.secretFiles),
  );

  return {
    rootDir,
    dockerfilePath,
    dockerContext,
    buildFilter,
    envVarsInvalid,
    secretFilesInvalid,
    secretFilesLimit,
  };
}

/** The form's required fields that are empty: marked once it was pressed. */
interface CreateBuildSourceEmptyFields {
  name: boolean;
  /** Render's form requires it for every language but Docker; its API and
   *  bex-api take an empty one and run none. */
  buildCommand: boolean;
  /** A variable row without a key beside other rows. */
  envKey: boolean;
}

export function createBuildSourceEmptyFields(
  form: CreateBuildSourceFormState,
): CreateBuildSourceEmptyFields {
  const isGit = isGitCreateTab(form.tab);
  return {
    name: form.name.trim() === "",
    buildCommand:
      isGit && form.runtime !== "docker" && form.buildCommand.trim() === "",
    envKey: isGit && firstBlankEnvRow(form.envVars) >= 0,
  };
}

export function isCreateBuildSourceSubmittable(
  form: CreateBuildSourceFormState,
): boolean {
  if (!isBuildSourceSourceChosen(form)) return false;
  if (!isValidLabel(form.name)) return false;
  if (Object.values(createBuildSourceEmptyFields(form)).includes(true)) {
    return false;
  }
  const errs = getCreateBuildSourceFieldErrors(form);
  return (
    !errs.rootDir &&
    !errs.dockerfilePath &&
    !errs.dockerContext &&
    !errs.buildFilter &&
    !errs.envVarsInvalid &&
    !errs.secretFilesInvalid &&
    !errs.secretFilesLimit
  );
}

function nonEmpty(value: string): string | undefined {
  const trimmed = value.trim();
  return trimmed || undefined;
}

/** The repository the create sends; null while the open tab holds none. */
export function repoToSend({
  tab,
  selectedRepo,
  gitUrl,
}: Pick<CreateBuildSourceFormState, "tab" | "selectedRepo" | "gitUrl">):
  string | null {
  if (tab === "github") return selectedRepo?.htmlUrl ?? null;
  return tab === "git" ? gitUrl.trim() : null;
}

/**
 * Builds the exact GraphQL `CreateBuildSource` mutation variables matching
 * Render's `POST /v1/build-sources` contract:
 * - Git sources omit `image`; Docker-only fields (`dockerfilePath`,
 *   `dockerContext`, `registryCredentialId`) are omitted for native runtimes,
 *   and `buildCommand` is omitted for `docker`.
 * - Image sources omit `git`, `envVars`, `secretFiles`, and `envGroupIds`.
 */
export function buildCreateBuildSourceParams(
  form: CreateBuildSourceFormState,
): Omit<CreateBuildSourceMutationVariables, "ownerId"> {
  const base: Omit<CreateBuildSourceMutationVariables, "ownerId"> = {
    name: form.name.trim(),
    ...(form.projectId ? { projectId: form.projectId } : {}),
    ...(form.serviceIds.length > 0 ? { serviceIds: form.serviceIds } : {}),
  };

  if (!isGitCreateTab(form.tab)) {
    return {
      ...base,
      image: {
        imageUrl: form.imageUrl.trim(),
        ...(nonEmpty(form.imageRegistryCredentialId)
          ? { registryCredentialId: form.imageRegistryCredentialId.trim() }
          : {}),
      },
    };
  }

  const isDocker = form.runtime === "docker";
  const paths = form.buildFilterPaths.map((p) => p.trim()).filter(Boolean);
  const ignoredPaths = form.buildFilterIgnored
    .map((p) => p.trim())
    .filter(Boolean);
  const envVars = submittableEnvVars(form.envVars);
  const secretFiles = submittableSecretFiles(form.secretFiles);

  return {
    ...base,
    git: {
      repoUrl: repoToSend(form) ?? "",
      runtime: form.runtime,
      ...(nonEmpty(form.branch) ? { branch: form.branch.trim() } : {}),
      ...(nonEmpty(form.rootDir) ? { rootDir: form.rootDir.trim() } : {}),
      ...(!isDocker && nonEmpty(form.buildCommand)
        ? { buildCommand: form.buildCommand }
        : {}),
      ...(isDocker && nonEmpty(form.dockerfilePath)
        ? { dockerfilePath: form.dockerfilePath.trim() }
        : {}),
      ...(isDocker && nonEmpty(form.dockerContext)
        ? { dockerContext: form.dockerContext.trim() }
        : {}),
      ...(isDocker && nonEmpty(form.gitRegistryCredentialId)
        ? { registryCredentialId: form.gitRegistryCredentialId.trim() }
        : {}),
      ...(paths.length > 0 || ignoredPaths.length > 0
        ? { buildFilter: { paths, ignoredPaths } }
        : {}),
    },
    ...(envVars.length > 0 ? { envVars } : {}),
    ...(secretFiles.length > 0 ? { secretFiles } : {}),
    ...(form.envGroupIds.length > 0 ? { envGroupIds: form.envGroupIds } : {}),
  };
}

/**
 * Extracts structured `BUILD_SOURCE_PARTIALLY_LINKED` details from a GraphQL
 * error when creating a Build Source succeeded and linked some services before
 * a subsequent service link failed.
 */
export function extractPartiallyLinkedError(
  err: unknown,
): BuildSourcePartiallyLinked | null {
  const ext = graphQLErrorExtensions(err, BUILD_SOURCE_PARTIALLY_LINKED_CODE);
  if (!ext) return null;
  const buildSourceId =
    typeof ext["buildSourceId"] === "string" ? ext["buildSourceId"] : "";
  const linkedServiceIds = Array.isArray(ext["linkedServiceIds"])
    ? ext["linkedServiceIds"].filter((v): v is string => typeof v === "string")
    : [];
  const failedServiceId =
    typeof ext["failedServiceId"] === "string" ? ext["failedServiceId"] : "";
  return {
    buildSourceId,
    linkedServiceIds,
    failedServiceId,
    message: refusalReason(err),
  };
}

/** Suggests a clean initial Build Source name from a repo name or image reference. */
export function suggestBuildSourceName(raw: string): string {
  const trimmed = raw
    .trim()
    .replace(/\/+$/, "")
    .replace(/\.git$/i, "");
  if (!trimmed) return "";
  // Strip digest/tag from image references before taking the final path segment.
  const withoutDigest = trimmed.split("@")[0] ?? trimmed;
  const lastSlash = withoutDigest.lastIndexOf("/");
  const segment =
    lastSlash >= 0 ? withoutDigest.slice(lastSlash + 1) : withoutDigest;
  const withoutTag = segment.split(":")[0] ?? segment;
  return withoutTag.slice(0, 100);
}

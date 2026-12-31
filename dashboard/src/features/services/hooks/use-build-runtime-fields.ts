import { useEffect } from "react";
import { isValidGitUrl, parseGitHubPage } from "@/common/lib/utils/git-url";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";
import { useRepoRuntimeDetection } from "@/features/services/hooks/use-repo-runtime-detection";
import { repoSlug } from "@/features/services/lib/repo";
import {
  RUNTIME_COMMANDS,
  type GitRuntime,
} from "@/features/services/lib/runtime";

interface BuildFields {
  runtime: GitRuntime;
  buildCommand: string;
  startCommand: string;
  dockerfilePath: string;
}

/** What a runtime starts its build fields with. */
function buildFieldsFor(runtime: GitRuntime): BuildFields {
  const { build, start } =
    runtime === "docker" ? { build: "", start: "" } : RUNTIME_COMMANDS[runtime];
  return {
    runtime,
    buildCommand: build,
    startCommand: start,
    dockerfilePath: "",
  };
}

const START = buildFieldsFor("node");

/** `fields` on another runtime, as Render's forms switch it: with that
 *  runtime's commands, but for one the customer typed. A Dockerfile build and a
 *  native one share neither a start command, which Docker's own is, nor a
 *  Dockerfile path: a value left behind would still be submitted. */
function onRuntime(fields: BuildFields, runtime: GitRuntime): BuildFields {
  const old = buildFieldsFor(fields.runtime);
  const next = buildFieldsFor(runtime);
  const sameKind = (fields.runtime === "docker") === (runtime === "docker");
  if (fields.buildCommand !== old.buildCommand) {
    next.buildCommand = fields.buildCommand;
  }
  if (sameKind && fields.startCommand !== old.startCommand) {
    next.startCommand = fields.startCommand;
  }
  return next;
}

/** The repository whose runtime a form can ask for: one picked on the GitHub
 *  tab, or a whole Public Git URL. A link to a branch or folder is one once the
 *  form has read which it names. */
function repoToRead({
  tab,
  selectedRepo,
  gitUrl,
  linkReading,
}: FormSource): string {
  if (tab === "github") return selectedRepo?.cloneUrl ?? "";
  const url = gitUrl.trim();
  const whole =
    isValidGitUrl(url) &&
    repoSlug(url)?.includes("/") &&
    parseGitHubPage(url) === null;
  return tab === "git" && whole && !linkReading ? url : "";
}

/**
 * The coupled build fields of a create form, kept with their repository.
 *
 * They start on the runtime its branch and folder are read to have, with that
 * runtime's commands, until the customer sets any of them: a later answer
 * preserves that explicit configuration. Choosing a runtime rewrites its
 * siblings in the same commit (`onRuntime`).
 */
export function useBuildRuntimeFields(
  source: FormSource,
  {
    branch,
    rootDir,
    hasRuntime = true,
  }: {
    branch: string;
    rootDir: string;
    /** A static site has none to read. */
    hasRuntime?: boolean;
  },
) {
  const { value, typed, update, fill } = useRepoField(source, { start: START });

  const { tab, selectedRepo } = source;
  const gitTab = tab === "github" ? "github" : "git";
  const repo = hasRuntime ? repoToRead(source) : "";
  const { runtime: detected, answer } = useRepoRuntimeDetection({
    repo,
    branch,
    rootDir,
    picked:
      gitTab === "github" &&
      branch === selectedRepo?.defaultBranch &&
      rootDir === "",
  });
  useEffect(() => {
    if (repo && detected) fill(repo, buildFieldsFor(detected), gitTab);
  }, [repo, detected, gitTab, fill]);

  return {
    ...value,
    /** The fields to submit: with the runtime still being read, when it is to
     *  replace these. A press right after an edit of the folder, as Enter in
     *  its field is, would otherwise build it as the last one. */
    answered: async (): Promise<BuildFields> => {
      const runtime = typed ? null : await answer?.();
      return runtime ? buildFieldsFor(runtime) : value;
    },
    setRuntime: (runtime: GitRuntime) =>
      update((fields) => onRuntime(fields, runtime)),
    setBuildCommand: (buildCommand: string) =>
      update((fields) => ({ ...fields, buildCommand })),
    setStartCommand: (startCommand: string) =>
      update((fields) => ({ ...fields, startCommand })),
    setDockerfilePath: (dockerfilePath: string) =>
      update((fields) => ({ ...fields, dockerfilePath })),
  };
}

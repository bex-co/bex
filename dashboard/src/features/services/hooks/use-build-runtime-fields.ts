import { useCallback } from "react";
import {
  useRepoField,
  type FormSource,
} from "@/features/services/hooks/use-repo-field";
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

/**
 * The four coupled build fields on the create-service form, kept with their
 * repository, and the one rule that binds them.
 *
 * Changing the runtime rewrites its siblings in the same commit: a Dockerfile
 * build has no build/start command, and a native runtime has no Dockerfile
 * path. The reset is the whole point — a value left behind from the previous
 * runtime is still submitted, which is how a stale dockerfilePath used to reach
 * the API after switching back to a native runtime. A detected runtime can
 * initialize these fields only until the user edits any of them; later probe
 * results must preserve that explicit configuration.
 */
export function useBuildRuntimeFields(source: FormSource) {
  const { value, update, fill } = useRepoField(source, { start: START });

  /** The runtime a picked GitHub repository was read to have. */
  const fillRuntime = useCallback(
    (repo: string, runtime: GitRuntime) =>
      fill(repo, buildFieldsFor(runtime), "github"),
    [fill],
  );

  return {
    ...value,
    fillRuntime,
    setRuntime: (runtime: GitRuntime) => update(() => buildFieldsFor(runtime)),
    setBuildCommand: (buildCommand: string) =>
      update((fields) => ({ ...fields, buildCommand })),
    setStartCommand: (startCommand: string) =>
      update((fields) => ({ ...fields, startCommand })),
    setDockerfilePath: (dockerfilePath: string) =>
      update((fields) => ({ ...fields, dockerfilePath })),
  };
}

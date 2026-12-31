import type { Translate } from "@/common/hooks/use-translations";

/** Render's native runtimes — everything the platform can build without a Dockerfile. */
export type NativeRuntime =
  "elixir" | "go" | "node" | "python" | "ruby" | "rust";

/** A repo-backed service's build strategy: a native runtime, or a Dockerfile. */
export type GitRuntime = NativeRuntime | "docker";

/** True for a native runtime; "docker", "image" and none are not. */
export function isNativeRuntime(
  runtime: string | null | undefined,
): runtime is NativeRuntime {
  return runtime != null && Object.hasOwn(RUNTIME_COMMANDS, runtime);
}

/**
 * True when a cron job builds with a native runtime rather than a Dockerfile or
 * prebuilt image. Determines Render's Settings → Deploy label/help ("Command"
 * vs "Docker Command"), including for native Build-Source-linked crons.
 */
export function isNativeCronCommand(
  runtime: string | null | undefined,
  builder: string | null | undefined,
): boolean {
  return isNativeRuntime(runtime) || (builder ?? "") === "native";
}

/**
 * True when a cron job's Command is operational — each run reads the saved
 * command, so editing it applies from the next run with no deploy. This
 * mirrors bex-api's `CronCommandOperational`
 * (`lego/types/v1alpha1/app_identity.go`, w10/m866) on the fields the service
 * view exposes: only a repo-backed native cron qualifies. A Dockerfile or
 * prebuilt-image cron carries a release-identity command — including one that
 * kept its native runtime for a switch back (w4/m202), whose view reports
 * runtime "image" — and so does a build-source-linked cron, which reads its
 * source's runtime for display but carries an empty repo.
 *
 * Cron-only: callers render this for cron jobs, as the server's predicate
 * requires `spec.type == cron_job`.
 */
export function isCronCommandOperational(
  runtime: string | null | undefined,
  builder: string | null | undefined,
  repo: string | null | undefined,
): boolean {
  return (repo ?? "") !== "" && isNativeCronCommand(runtime, builder);
}

/** The default build/start commands each native runtime is seeded with. */
export const RUNTIME_COMMANDS: Record<
  NativeRuntime,
  { build: string; start: string }
> = {
  elixir: {
    build: "mix deps.get --only prod && mix compile",
    start: "mix phx.server",
  },
  go: { build: "go build -o app .", start: "./app" },
  node: { build: "npm install", start: "npm start" },
  python: {
    build: "pip install -r requirements.txt",
    start: "gunicorn app:app",
  },
  ruby: { build: "bundle install", start: "bundle exec puma" },
  rust: { build: "cargo build --release", start: "cargo run --release" },
};

// Ladder order for the runtime picker — most-used first, `docker` last because
// it swaps the whole build form. Deliberately not RUNTIME_COMMANDS' key order.
export const RUNTIME_DEFS: { id: GitRuntime; labelKey: string }[] = [
  { id: "node", labelKey: "services.createRuntimeNode" },
  { id: "python", labelKey: "services.createRuntimePython" },
  { id: "go", labelKey: "services.createRuntimeGo" },
  { id: "ruby", labelKey: "services.createRuntimeRuby" },
  { id: "rust", labelKey: "services.createRuntimeRust" },
  { id: "elixir", labelKey: "services.createRuntimeElixir" },
  { id: "docker", labelKey: "services.createRuntimeDocker" },
];

/** A runtime by the picker's name for it; one the picker lacks, as stored. */
export function runtimeLabel(t: Translate, runtime: string): string {
  const def = RUNTIME_DEFS.find(({ id }) => id === runtime);
  return def ? t(def.labelKey) : runtime;
}

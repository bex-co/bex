import { humanizeToken } from "../../common/format-util";
import type { Translate } from "../../common/vocabulary";
import { en } from "../../translations/en";
import type { TimelineEvent } from "./timeline";

/** The kinds of event with sentences of their own; the others share the rest. */
const SCOPES: Record<string, string> = {
  server_failed: "instance",
  build_ended: "build",
  job_run_ended: "job",
};

const SENTENCE_KEYS = new Set(
  Object.entries(en.events.reasons).flatMap(([key, value]) =>
    typeof value === "string"
      ? [key]
      : Object.keys(value).map((own) => `${key}.${own}`),
  ),
);

/** bex-api's word for a failed health check that recorded no result, which the
 * event's own sentence says already. */
const UNHEALTHY_WITHOUT_RESULT = "The instance failed its health check";

/** "512Mi" as the dashboard writes it: "512 MB". */
const formatMemory = (limit: string) =>
  limit.replace(/^(\d+(?:\.\d+)?)([MG])i?$/, "$1 $2B");

/**
 * Why an event happened, in the dashboard's words (`eventReasonKey` in
 * dashboard/src/features/services/lib/event-reason.ts). A reason of a newer
 * server is shown as its name.
 */
export function eventReason(
  { type, details }: TimelineEvent,
  t: Translate,
): string | null {
  const code = details?.reasonCode;
  if (!code) return null;
  const { exitCode, memoryLimit, evictionReason, unhealthy } = details;
  // The server's own English, which the dashboard shows in every language.
  let result = code === "evicted" ? evictionReason : unhealthy;
  if (result === UNHEALTHY_WITHOUT_RESULT) result = null;
  const say = (key: string) =>
    t(`events.reasons.${key}`, {
      exitCode,
      memory: formatMemory(memoryLimit ?? ""),
      result,
    });

  let variant = "";
  if (code === "oom_killed") variant = memoryLimit ? "" : "_no_limit";
  else if (result) variant = code === "evicted" ? "_reason" : "_result";
  const own = `${SCOPES[type ?? ""]}.${code}`;
  const key = [own + variant, own, code].find((known) =>
    SENTENCE_KEYS.has(known),
  );
  if (!key || (code === "non_zero_exit" && exitCode == null))
    return t("events.reason", { reason: humanizeToken(code) });

  // How an instance that was restarted ended, when not with 0.
  const restart = `${own}_${exitCode === 137 ? "137" : "exit"}`;
  return exitCode && SENTENCE_KEYS.has(restart)
    ? `${say(key)}\n${say(restart)}`
    : say(key);
}

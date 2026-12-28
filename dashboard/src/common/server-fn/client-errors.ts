import type { ClientErrorReport } from "@/common/lib/client-errors";
import { ROUTE_SKELETON_MANIFEST } from "@/common/lib/route-skeleton-manifest";
import { writeServerLog, type ServerLogWriter } from "@/common/lib/server-log";

/**
 * POST /api/client-errors: one log line per crash of the dashboard in a browser
 * or of the mobile app (`mobile/src/common/client-errors.ts`), and per refusal
 * of the content security policy.
 *
 * Anyone can post here, signed in or not, so nothing sent is trusted: every
 * field must match a narrow pattern, a report that does not is dropped, the
 * body is capped, and a pod writes at most `MAX_LINES` a minute of each type.
 * The line says no more than the report may: no message, no address with an id
 * in it, and nothing about who sent it.
 */
const MAX_BODY_BYTES = 8 * 1024;
const MAX_LINES = 30;
const WINDOW_MS = 60_000;

// This minute's reports. Each type has a limit of its own, so a page that
// reports many policy refusals leaves the crashes theirs.
const reports = { client_error: 0, csp_refused: 0 };

/** Test seam: start a fresh minute. */
export function resetClientErrorLimitForTests(): void {
  reports.client_error = reports.csp_refused = 0;
}

const NAME = /^\w{1,60}$/;
// A route template, `/services/$serviceId/logs`.
const ROUTE = /^\/[\w$./-]{0,120}$/;
// Android's column is an offset in the app's whole bundle, so it grows longer.
const PLACE =
  /^(?:[\w.$-]{1,120}\.js:\d{1,7}:\d{1,7}|(?:index\.android\.bundle|main\.jsbundle):\d{1,7}:\d{1,8})$/;
const FUNCTION = /^[\w$]{1,80}$/;
const PLATFORM = /^(?:ios|android)$/;
const VERSION = /^\d{1,4}\.\d{1,4}\.\d{1,4}$/;
const DIRECTIVE = /^[a-z-]{1,40}$/;

type Fields = Record<string, unknown>;

function isFields(value: unknown): value is Fields {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function matching(value: unknown, pattern: RegExp): string | undefined {
  return typeof value === "string" && pattern.test(value) ? value : undefined;
}

function crashLine(report: Fields) {
  const kind = matching(report.kind, /^(route|chunk|script)$/) as
    ClientErrorReport["kind"] | undefined;
  const name = matching(report.name, NAME);
  const path = matching(report.route, ROUTE);
  if (!kind || !name || !path) return undefined;
  const fn = matching(report.fn, FUNCTION);
  const at = matching(report.at, PLACE);
  const build = [
    matching(report.platform, PLATFORM),
    matching(report.version, VERSION),
  ]
    .filter(Boolean)
    .join(" ");
  const msg = [
    `client_error ${kind} ${name}`,
    fn && `in ${fn}`,
    at && `at ${at}`,
    build && `on ${build}`,
  ];
  return {
    type: "client_error" as const,
    msg: msg.filter(Boolean).join(" "),
    path,
  };
}

/** What a policy refused: a keyword (`inline`, `eval`, `data`) or an origin,
 * never the rest of an address. Undefined for a browser extension's own. */
function refused(value: unknown): string | undefined {
  if (typeof value !== "string") return undefined;
  if (/^[a-z-]{1,30}$/.test(value)) return value;
  const url = URL.parse(value);
  return url && /^(https?|wss?):$/.test(url.protocol)
    ? `${url.protocol}//${url.host}`.slice(0, 120)
    : undefined;
}

const TEMPLATES = Object.keys(ROUTE_SKELETON_MANIFEST).map((template) => ({
  template,
  parts: template.split("/").filter(Boolean),
}));

/** The route template of the page at `url`, which names no id: the one that
 * matches with the most words of its own. Undefined when none does. */
function routeTemplate(url: URL): string | undefined {
  const path = url.pathname.split("/").filter(Boolean);
  let best: { template: string; words: number } | undefined;
  for (const { template, parts } of TEMPLATES) {
    const splat = parts.at(-1) === "$";
    const named = splat ? parts.slice(0, -1) : parts;
    if (splat ? path.length <= named.length : path.length !== named.length) {
      continue;
    }
    if (!named.every((part, i) => part.startsWith("$") || part === path[i])) {
      continue;
    }
    // A splat matches what nothing else does.
    const words = named.filter((part) => !part.startsWith("$")).length;
    const score = splat ? words - 0.5 : words;
    if (!best || score > best.words) best = { template, words: score };
  }
  return best?.template;
}

function position(value: unknown): number {
  return Number.isInteger(value) && Number(value) >= 0 ? Number(value) : 0;
}

/**
 * Where in the dashboard a refusal came from, or undefined when nothing shows
 * that it did: a visitor's browser may add scripts of its own to the page, and
 * refusing those is the policy's work.
 *
 * The policy runs a script with an address only when the dashboard loaded it,
 * so what such a script asked for is the dashboard's: `index-1a2b3c4d.js:1:234`,
 * or another party's origin (`https://js.stripe.com`). So is anything of the
 * page's own origin the policy refused, which its HTML asked for: `document`.
 */
function dashboardSource(report: Fields, page: URL | null): string | undefined {
  if (!page) return undefined;
  const file = report["source-file"];
  const source = typeof file === "string" ? URL.parse(file) : null;
  if (source && /^https?:$/.test(source.protocol)) {
    if (source.origin !== page.origin) return source.origin.slice(0, 120);
    const asset = /^\/_assets\/([\w.$-]{1,120}\.js)$/.exec(
      source.pathname,
    )?.[1];
    if (asset) {
      return `${asset}:${position(report["line-number"])}:${position(report["column-number"])}`;
    }
  }
  const blocked = report["blocked-uri"];
  return typeof blocked === "string" &&
    URL.parse(blocked)?.origin === page.origin
    ? "document"
    : undefined;
}

function policyLine(report: Fields) {
  const directive = matching(
    report["effective-directive"] ?? report["violated-directive"],
    DIRECTIVE,
  );
  const blocked = refused(report["blocked-uri"]);
  const source = report["source-file"];
  const extension =
    typeof source === "string" && /^[a-z-]+-extension/.test(source);
  if (!directive || !blocked || extension) return undefined;
  const uri = report["document-uri"];
  const page = typeof uri === "string" ? URL.parse(uri) : null;
  const from = dashboardSource(report, page);
  return {
    type: "csp_refused" as const,
    // log-shipper.yaml counts the lines that end in `in <source>`.
    msg: `csp_refused ${directive} ${blocked}${from ? ` in ${from}` : ""}`,
    path: page ? routeTemplate(page) : undefined,
  };
}

/** The body as text, or undefined once it passes the cap. */
async function boundedText(request: Request): Promise<string | undefined> {
  const reader = request.body?.getReader();
  if (!reader) return "";
  const decoder = new TextDecoder();
  let size = 0;
  let text = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) return text + decoder.decode();
    size += value.byteLength;
    if (size > MAX_BODY_BYTES) {
      await reader.cancel();
      return undefined;
    }
    text += decoder.decode(value, { stream: true });
  }
}

type Line = NonNullable<ReturnType<typeof crashLine | typeof policyLine>>;

/** Write a line within its type's limit. A type's minute starts at its first
 * report, and says at its end how many were dropped. */
function writeLimited({ type, ...line }: Line, out?: ServerLogWriter): void {
  if (reports[type]++ === 0) {
    setTimeout(() => {
      const dropped = reports[type] - MAX_LINES;
      reports[type] = 0;
      if (dropped <= 0) return;
      const msg = `${type} reports over the limit dropped: ${dropped}`;
      writeServerLog({ level: "warn", msg }, out);
    }, WINDOW_MS).unref();
  }
  if (reports[type] <= MAX_LINES) {
    writeServerLog({ level: "warn", ...line }, out);
  }
}

export async function receiveClientError(
  request: Request,
  out?: ServerLogWriter,
): Promise<Response> {
  const text = await boundedText(request);
  if (text === undefined) return new Response(null, { status: 413 });
  let body: unknown;
  try {
    body = JSON.parse(text);
  } catch {
    return new Response(null, { status: 400 });
  }
  if (!isFields(body)) return new Response(null, { status: 400 });
  const policy = body["csp-report"];
  const line = isFields(policy) ? policyLine(policy) : crashLine(body);
  if (line) writeLimited(line, out);
  return new Response(null, { status: 204 });
}

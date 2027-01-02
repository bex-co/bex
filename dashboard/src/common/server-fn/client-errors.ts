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
 * body is capped, and a pod writes at most `MAX_LINES` a minute of each type,
 * `MAX_CLIENT_LINES` of them for one client, and as many again of those no
 * alert counts. The line says no more than the report may: no message, no
 * address with an id in it, and nothing about who sent it.
 */
const MAX_BODY_BYTES = 8 * 1024;
const MAX_LINES = 30;
// As many crashes as one page or one launch of the app reports.
const MAX_CLIENT_LINES = 10;
const WINDOW_MS = 60_000;

/** A minute's reports under one limit, and the lines written for them: in all,
 * and by client. Only a written line adds a client, so there are at most
 * `MAX_LINES` of them. */
const freshMinute = () => ({
  reports: 0,
  lines: 0,
  clientLines: new Map<string, number>(),
});

// The minutes that have begun, by limit. Each type has a limit of its own, so a
// page that reports many policy refusals leaves the crashes theirs, and within a
// type the reports that an alert counts have one apart from the rest.
const minutes = new Map<string, ReturnType<typeof freshMinute>>();

/** Test seam: start a fresh minute. */
export function resetClientErrorLimitForTests(): void {
  minutes.clear();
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
    // ClientErrorsReported leaves `chunk` out: such a page reloads itself.
    counted: kind !== "chunk",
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

/** Whether `script-src` of the policy a report repeats names the host `script`
 * came from, itself or under a `*.` wildcard. */
function policyNames(script: URL, policy: unknown): boolean {
  if (typeof policy !== "string") return false;
  const sources = /(?:^|;)\s*script-src\s([^;]*)/.exec(policy)?.[1] ?? "";
  return sources.split(/\s+/).some((source) => {
    const named = URL.parse(source);
    if (named?.protocol !== script.protocol) return false;
    return named.host.startsWith("*.")
      ? script.host.endsWith(named.host.slice(1))
      : script.host === named.host;
  });
}

/**
 * Where in the dashboard a refusal came from, or undefined when nothing shows
 * that it did: a visitor's browser may add scripts of its own to the page, and
 * what those ask for is not the dashboard's.
 *
 * Under 'strict-dynamic' the browser runs a script from any address once some
 * script adds it to the page, so running does not make it the dashboard's. A
 * file of the build is: `index-1a2b3c4d.js:1:234`. So is another party's
 * script from a host the policy names (`https://js.stripe.com`), and anything
 * of the page's own origin the policy refused, which its HTML asked for:
 * `document`.
 */
function dashboardSource(report: Fields, page: URL | null): string | undefined {
  if (!page) return undefined;
  const file = report["source-file"];
  const source = typeof file === "string" ? URL.parse(file) : null;
  if (source && /^https?:$/.test(source.protocol)) {
    if (source.origin !== page.origin) {
      return policyNames(source, report["original-policy"])
        ? source.origin.slice(0, 120)
        : undefined;
    }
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
    counted: from !== undefined,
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

/**
 * The client a report counts against: the address bex's edge names in
 * `True-Client-IP`, whatever the caller sent there, and for IPv6 its /64, as
 * `netutil.SourceKey` counts one. Requests without the header count as one.
 */
function clientKey(request: Request): string {
  const address = request.headers.get("true-client-ip") ?? "";
  if (!address.includes(":")) return address;
  const [head, tail = []] = address
    .split("::")
    .map((side) => side.split(":").filter(Boolean));
  const zeros = Math.max(0, 8 - head.length - tail.length);
  return [...head, ...Array<string>(zeros).fill("0"), ...tail]
    .slice(0, 4)
    .join(":");
}

/** Write a line within its limit and its client's. A limit's minute starts at
 * its first report, and says at its end how many were dropped. */
function writeLimited(
  { type, counted, ...line }: Line,
  client: string,
  out?: ServerLogWriter,
): void {
  const limit = `${type} ${counted}`;
  const minute = minutes.get(limit) ?? freshMinute();
  if (minute.reports++ === 0) {
    minutes.set(limit, minute);
    setTimeout(() => {
      minutes.delete(limit);
      const dropped = minute.reports - minute.lines;
      if (dropped === 0) return;
      // A kind after the type would make log-shipper.yaml count this as a crash.
      const msg = `${type} reports over the limit dropped: ${dropped}`;
      writeServerLog({ level: "warn", msg }, out);
    }, WINDOW_MS).unref();
  }
  const clientLines = minute.clientLines.get(client) ?? 0;
  if (minute.lines >= MAX_LINES || clientLines >= MAX_CLIENT_LINES) return;
  minute.lines++;
  minute.clientLines.set(client, clientLines + 1);
  writeServerLog({ level: "warn", ...line }, out);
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
  if (line) writeLimited(line, clientKey(request), out);
  return new Response(null, { status: 204 });
}

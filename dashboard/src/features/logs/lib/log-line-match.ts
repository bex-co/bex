import { instanceSlug } from "@/common/lib/instance-slug";
import { stripAnsi } from "./ansi";
import { goLowercase } from "./go-lowercase";
import type { LogLine } from "../types";

/**
 * A log search matched in the browser, over lines already read, as bex-api
 * matches the same search over its store (`internal/logs/filterpattern.go`):
 * a deploy's page filters its merged build, pre-deploy and application lines
 * this way (w4/825). Every value takes Render's three forms (its list-logs
 * docs: "wildcards and regex are supported", w8/176): `/…/` is a regular
 * expression matched unanchored, a value with `*` a wildcard pattern, `*`
 * matching any run of characters, and anything else a literal.
 */
export interface LogLineSearch {
  /** The free text: found anywhere in the line's displayed text. */
  text: string;
  /** A level the line's `level` label takes. */
  level: string;
  /** The instance the line came from. */
  instance: string;
}

/** A `/…/` value's expression, or undefined for any other value. */
function regexBody(value: string): string | undefined {
  return value.length >= 3 && value.startsWith("/") && value.endsWith("/")
    ? value.slice(1, -1)
    : undefined;
}

/**
 * An RE2 expression as a JavaScript one, or null when it does not compile
 * (the server refuses it, so it matches nothing here). RE2's leading flag
 * group, `(?i)` and the like, becomes the expression's flags, which
 * JavaScript has no inline form for.
 */
function compile(body: string): RegExp | null {
  const flags = /^\(\?([ims]+)\)/.exec(body);
  try {
    return flags
      ? new RegExp(body.slice(flags[0].length), flags[1])
      : new RegExp(body);
  } catch {
    return null;
  }
}

function quote(literal: string): string {
  return literal.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/** A `*` pattern as an expression, `*` matching any run of characters. */
function wildcard(pattern: string): string {
  return pattern.split("*").map(quote).join(".*");
}

/**
 * Whether a label holds one value: an expression anywhere in it, a wildcard
 * pattern or a literal across the whole of it (`labelValueAlternative`).
 */
function labelMatcher(value: string): (label: string) => boolean {
  const body = regexBody(value);
  if (body !== undefined) {
    const re = compile(body);
    return (label) => re?.test(label) ?? false;
  }
  if (value.includes("*")) {
    const re = new RegExp(`^(?:${wildcard(value)})$`);
    return (label) => re.test(label);
  }
  return (label) => label === value;
}

/**
 * Whether a line came from an instance (`resolveInstanceSelectors`): as
 * `labelMatcher` does, and a literal with no `-` is also the slug a line shows
 * in brackets (`18cfc`), which bex-api reads as the line's own resource's
 * `<resource>-18cfc` (w3-routine/240).
 */
function instanceMatcher(value: string): (instance: string) => boolean {
  const matches = labelMatcher(value);
  if (
    value.includes("-") ||
    value.includes("*") ||
    regexBody(value) !== undefined
  ) {
    return matches;
  }
  return (instance) => matches(instance) || instanceSlug(instance) === value;
}

/**
 * The labels a level filter selects (`storedLevels`): `warning` also takes
 * the `warn` that lines stored before w8/031 carry, and `fatal` the `error`
 * a fatal line is stored as. Render's other level names select their own.
 */
function levelValues(level: string): string[] {
  const lower = level.toLowerCase();
  switch (lower) {
    case "warning":
    case "warn":
      return ["warning", "warn"];
    case "fatal":
      return ["error", "fatal"];
    case "notice":
    case "critical":
    case "alert":
    case "emergency":
      return [lower];
    default:
      return [level];
  }
}

/**
 * Whether the displayed text holds the search (`textMatcher`): an expression
 * on the text as shown, a wildcard pattern or a literal on its lowercase,
 * folded as Go folds it.
 */
function textMatcher(text: string): (shown: string) => boolean {
  const body = regexBody(text);
  if (body !== undefined) {
    const re = compile(body);
    return (shown) => re?.test(shown) ?? false;
  }
  const term = goLowercase(text);
  if (term.includes("*")) {
    const re = new RegExp(wildcard(term));
    return (shown) => re.test(goLowercase(shown));
  }
  return (shown) => goLowercase(shown).includes(term);
}

/**
 * The test a line passes for a search, or null when the search sets nothing.
 * The text is matched against what the line shows, not its color escapes,
 * so a term spanning one still finds its line.
 */
export function logLineMatcher(
  search: LogLineSearch,
): ((line: LogLine) => boolean) | null {
  const tests: ((line: LogLine) => boolean)[] = [];
  if (search.text) {
    const matches = textMatcher(search.text);
    tests.push((line) => matches(stripAnsi(line.message)));
  }
  if (search.level) {
    const matchers = levelValues(search.level).map(labelMatcher);
    tests.push((line) => matchers.some((matches) => matches(line.level)));
  }
  if (search.instance) {
    const matches = instanceMatcher(search.instance);
    tests.push((line) => matches(line.instance));
  }
  if (tests.length === 0) return null;
  return (line) => tests.every((test) => test(line));
}

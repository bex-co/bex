// Standard 5-field cron helpers shared by the create form and the Settings
// editor. isValidCron accepts exactly what bex-api's checkCronSchedule accepts:
// five fields, each parsed the way github.com/robfig/cron/v3 parses it — the
// parser behind both bex-api's check and the Kubernetes CronJob controller.
// Both sides are tested against one vector table
// (lego/backend/internal/apps/testdata/cron-schedule-vectors.json), so the form
// can neither pass a schedule the server refuses (w1/m145: "0 0 * * 7" previewed
// as "Every Sunday", then failed on submit) nor refuse one it accepts.

type FieldSpec = {
  min: number;
  max: number;
  /** lower-cased names → numeric value (e.g. jan→1, sun→0) */
  names?: ReadonlyMap<string, number>;
};

const MONTHS: ReadonlyMap<string, number> = new Map([
  ["jan", 1],
  ["feb", 2],
  ["mar", 3],
  ["apr", 4],
  ["may", 5],
  ["jun", 6],
  ["jul", 7],
  ["aug", 8],
  ["sep", 9],
  ["oct", 10],
  ["nov", 11],
  ["dec", 12],
]);

const WEEKDAYS: ReadonlyMap<string, number> = new Map([
  ["sun", 0],
  ["mon", 1],
  ["tue", 2],
  ["wed", 3],
  ["thu", 4],
  ["fri", 5],
  ["sat", 6],
]);

// Field order: minute, hour, day-of-month, month, day-of-week, with robfig's
// bounds (spec.go). Day-of-week is 0-6: unlike Vixie cron, 7 is not Sunday.
const FIELDS: FieldSpec[] = [
  { min: 0, max: 59 },
  { min: 0, max: 23 },
  { min: 1, max: 31 },
  { min: 1, max: 12, names: MONTHS },
  { min: 0, max: 6, names: WEEKDAYS },
];

// robfig's mustParseInt: Go's strconv.Atoi (an optional "+", decimal digits
// that fit an int64) with negatives refused.
function parseUint(raw: string): number | null {
  // Leading zeros don't count toward overflow ("000…05" is 5). They are stripped
  // in a second pass: folding them into this pattern as "0*(\d+)" backtracks
  // quadratically on a long pasted run of zeros, once per keystroke.
  const digits = /^\+?(\d+)$/.exec(raw)?.[1].replace(/^0+(?=\d)/, "");
  if (digits === undefined) return null;
  const overflows =
    digits.length > 19 ||
    (digits.length === 19 && digits > "9223372036854775807");
  return overflows ? null : Number(digits);
}

function parseIntOrName(raw: string, spec: FieldSpec): number | null {
  return spec.names?.get(raw.toLowerCase()) ?? parseUint(raw);
}

// validRange ports robfig's getRange for one list item — number, or
// number-number, optionally /step, where "*" or "?" stands for the whole field.
// Its quirks are kept on purpose (the vector table pins each one): anything
// after "*-" is ignored, and "N/step" means "N-max/step".
function validRange(expr: string, spec: FieldSpec): boolean {
  const rangeAndStep = expr.split("/");
  const lowAndHigh = rangeAndStep[0].split("-");
  let start: number | null = spec.min;
  let end: number | null = spec.max;
  if (lowAndHigh[0] !== "*" && lowAndHigh[0] !== "?") {
    if (lowAndHigh.length > 2) return false;
    start = parseIntOrName(lowAndHigh[0], spec);
    end = lowAndHigh.length === 1 ? start : parseIntOrName(lowAndHigh[1], spec);
  }
  if (start === null || end === null || rangeAndStep.length > 2) return false;
  let step = 1;
  if (rangeAndStep.length === 2) {
    const parsed = parseUint(rangeAndStep[1]);
    if (parsed === null) return false;
    step = parsed;
    if (lowAndHigh.length === 1) end = spec.max;
  }
  return start >= spec.min && end <= spec.max && start <= end && step !== 0;
}

// expandRange is validRange's value set for one already-valid list item, with
// robfig's star bit: a bare "*"/"?" (step 1) marks the field unrestricted.
function expandRange(
  expr: string,
  spec: FieldSpec,
): { values: number[]; star: boolean } {
  const rangeAndStep = expr.split("/");
  const lowAndHigh = rangeAndStep[0].split("-");
  let start = spec.min;
  let end = spec.max;
  let star = lowAndHigh[0] === "*" || lowAndHigh[0] === "?";
  if (!star) {
    start = parseIntOrName(lowAndHigh[0], spec) ?? spec.min;
    end =
      lowAndHigh.length === 1
        ? start
        : (parseIntOrName(lowAndHigh[1], spec) ?? start);
  }
  let step = 1;
  if (rangeAndStep.length === 2) {
    step = parseUint(rangeAndStep[1]) ?? 1;
    if (lowAndHigh.length === 1) end = spec.max;
    if (step > 1) star = false;
  }
  const values: number[] = [];
  for (let v = start; v <= end; v += step) values.push(v);
  return { values, star };
}

function expandField(field: string, spec: FieldSpec) {
  const items = field
    .split(",")
    .filter(Boolean)
    .map((expr) => expandRange(expr, spec));
  return {
    values: new Set(items.flatMap((item) => item.values)),
    star: items.some((item) => item.star),
  };
}

// Longest each month can be (February in a leap year): a day-of-month that
// exceeds every listed month's length never matches.
const MONTH_MAX_DAYS = [31, 29, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];

// neverFires reports whether five parsed fields have no date to fire on
// (w4/197), e.g. "0 0 31 2 *", or a field emptied by its list (", * * * *").
// robfig ANDs day-of-month with day-of-week when either is a star and ORs them
// otherwise; every month holds every weekday, so only a star day-of-week can
// leave nothing to match — when no listed day exists in any listed month.
function neverFires(fields: string[]): boolean {
  const expanded = fields.map((field, i) => expandField(field, FIELDS[i]));
  // Minute, hour and month match on every firing date: a list of only empty
  // items (", * * * *") parses to no values, which leaves robfig's bitset
  // empty, so nothing ever matches.
  if (
    expanded[0].values.size === 0 ||
    expanded[1].values.size === 0 ||
    expanded[3].values.size === 0
  )
    return true;
  const dom = expanded[2];
  const months = expanded[3];
  const dow = expanded[4];
  const domHasDay = [...months.values].some((month) =>
    [...dom.values].some((day) => day <= MONTH_MAX_DAYS[month - 1]),
  );
  // Neither day field is a star: robfig ORs them, so an emptied one (",")
  // contributes no days and the other's days still fire — bex-api accepts
  // "0 0 , * 1" (the shared vector table). Only when neither side can match
  // does the schedule never fire. Under the AND either star selects, an
  // emptied day field leaves nothing to match.
  if (!dom.star && !dow.star) return !domHasDay && dow.values.size === 0;
  if (dom.values.size === 0 || dow.values.size === 0) return true;
  return !domHasDay;
}

/**
 * A schedule's fields as Go reads them: bex-api and robfig split on
 * unicode.IsSpace (strings.Fields), whose set differs from JS whitespace by
 * exactly two code points — U+0085 NEL splits in Go only, U+FEFF in JS only
 * (trim included). Splitting on JS whitespace therefore accepted a
 * U+FEFF-separated schedule bex-api refuses and refused a U+0085-separated
 * one it accepts; the shared vectors pin both.
 */
const GO_SPACE_CHARS =
  "\\t\\n\\v\\f\\r \\u0085\\u00a0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000";
const GO_SPACE_EDGE = new RegExp(`^[${GO_SPACE_CHARS}]+|[${GO_SPACE_CHARS}]+$`, "g");
const GO_SPACE_RUN = new RegExp(`[${GO_SPACE_CHARS}]+`);

/** The fields of a schedule, split and padded as Go's strings.Fields reads them. */
export function cronFields(s: string): string[] {
  return s.replace(GO_SPACE_EDGE, "").split(GO_SPACE_RUN);
}

/**
 * Why bex-api would refuse a 5-field schedule, or null when it accepts it:
 * "format" for anything robfig's parser rejects, "never_fires" for a schedule
 * that parses but has no date to fire on (bex-api's SCHEDULE_NEVER_FIRES).
 * Fields are expanded only after every item parses, so expansion is bounded
 * by the field's own range: a step of 0 or an out-of-range bound is a format
 * error, never an unbounded loop (w5/070).
 */
export function cronScheduleProblem(
  s: string,
): "format" | "never_fires" | null {
  const fields = cronFields(s);
  if (fields.length !== 5) return "format";
  // robfig splits a list with strings.FieldsFunc, which drops empty items.
  const parses = fields.every((field, i) =>
    field
      .split(",")
      .filter(Boolean)
      .every((expr) => validRange(expr, FIELDS[i])),
  );
  if (!parses) return "format";
  return neverFires(fields) ? "never_fires" : null;
}

/** Returns true if s is a valid standard 5-field cron expression that fires. */
export function isValidCron(s: string): boolean {
  return cronScheduleProblem(s) === null;
}

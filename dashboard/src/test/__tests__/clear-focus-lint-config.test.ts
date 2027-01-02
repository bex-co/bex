import { resolve } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";

// `yarn lint` refuses a button that empties a search (w3-routine/338), loads
// more rows or clears filters (w3-routine/343) and leaves the keyboard on no
// element, a field that Enter does not submit from (w3-routine/344), a button
// that submits without saying so (w3-routine/351), and a field marked wrong
// that does not say why (w3-routine/392) or a reason beside one that is not
// marked (w3-routine/397): these ask ESLint itself, with the real config. The
// fixture is not on disk, so the type-aware rules are off.
const FIXTURE = "src/features/clear-focus-fixture.tsx";
const eslint = new ESLint({
  cwd: resolve(import.meta.dirname, "../../.."),
  overrideConfig: { ...tseslint.configs.disableTypeChecked, files: [FIXTURE] },
});

const lint = (handler: string) =>
  lintElement(`<button type="button" ${handler}>Reset</button>`);

async function lintElement(element: string) {
  const [result] = await eslint.lintText(
    `export function Fixture({ t, list, loadMore, fetchMore, setSearch, setFilters, box, focusNext }) {
  return ${element};
}
`,
    { filePath: FIXTURE },
  );
  return result.messages
    .map((message) => message.ruleId)
    .filter((rule) => rule === "no-restricted-syntax");
}

describe("the cleared search lint", () => {
  it.each([
    ["a setter", `onClick={() => setSearch("")}`],
    ["one of several", `onClick={() => { setSearch(""); setFilters([]); }}`],
    ["a box's own clear button", `onClick={() => onChange("")}`],
    ["a branch", `onClick={() => (box ? setFilters([]) : setSearch(""))}`],
    ["a field of the filters", `onClick={() => setFilters({ search: "" })}`],
    ["another component's button", `onReset={() => setSearch("")}`],
  ])("refuses %s that only empties it", async (_, handler) => {
    expect(await lint(handler)).toEqual(["no-restricted-syntax"]);
  });

  it.each([
    [
      "the box focused",
      `onClick={() => { setSearch(""); box.current?.focus(); }}`,
    ],
    [
      "useFocusNext",
      `onClick={() => { setSearch(""); focusNext(() => box.current); }}`,
    ],
    ["the box's own typing", `onChange={() => setSearch("")}`],
    ["a button that empties nothing", `onClick={() => setSearch("web")}`],
    ["another field", `onClick={() => { setTyped(""); setOpen(true); }}`],
  ])("allows %s", async (_, handler) => {
    expect(await lint(handler)).toEqual([]);
  });
});

describe("the Load more lint", () => {
  it.each([
    ["the list's own", `<Button onClick={loadMore}>More</Button>`],
    ["a hook's", `<Button onClick={() => void list.loadOlder()}>More</Button>`],
    ["Apollo's", `<Button onClick={() => void fetchMore({})}>More</Button>`],
  ])("refuses %s button", async (_, element) => {
    expect(await lintElement(element)).toEqual(["no-restricted-syntax"]);
  });

  it("allows LoadMore", async () => {
    expect(
      await lintElement(
        `<LoadMore list={box} loading={false} onLoad={list.loadMore}>More</LoadMore>`,
      ),
    ).toEqual([]);
  });
});

describe("the cleared filters lint", () => {
  it.each([
    ["clearFilters", `<Button onClick={go}>{t("logs.clearFilters")}</Button>`],
    [
      "resetFilters",
      `<button type="button">{t("metrics.projectResetFilters")}</button>`,
    ],
    ["filtersReset", `<Button>{t("metrics.filtersReset")}<Icon /></Button>`],
    ["filterShowAll", `<Button>{t("services.eventsFilterShowAll")}</Button>`],
  ])("refuses a plain button named %s", async (_, element) => {
    expect(await lintElement(element)).toEqual(["no-restricted-syntax"]);
  });

  it.each([
    [
      "ClearFilters",
      `<ClearFilters first={() => box.current} onClear={setFilters}>{t("logs.clearFilters")}</ClearFilters>`,
    ],
    [
      "a menu's own item",
      `<CommandItem onSelect={setFilters}>{t("logs.clearFilters")}</CommandItem>`,
    ],
  ])("allows %s", async (_, element) => {
    expect(await lintElement(element)).toEqual([]);
  });
});

describe("the Enter lint", () => {
  const SAVE = `<Button type="submit">Save</Button>`;

  it.each([
    [
      "a dialog's field in no form",
      `<DialogContent><Input />${SAVE}</DialogContent>`,
    ],
    [
      "a field that submits by itself",
      `<Input onKeyDown={(e) => { if (e.key === "Enter") void save(); }} />`,
    ],
    ["a button that says nothing", `<button onClick={add}>Add</button>`],
    [
      "one that does while its button is on",
      `<Input onKeyDown={(e) => { if (e.key === "Enter" && canSave) save(); }} />`,
    ],
  ])("refuses %s", async (_, element) => {
    expect(await lintElement(element)).toEqual(["no-restricted-syntax"]);
  });

  it.each([
    [
      "DialogForm",
      `<DialogContent><DialogForm onSubmit={save}><Input />${SAVE}</DialogForm></DialogContent>`,
    ],
    [
      "a form of the dialog's own",
      `<DialogContent><form onSubmit={save}><Input />${SAVE}</form></DialogContent>`,
    ],
    ["a button of a type", `<button type="button">Add</button>`],
    ["a button of its caller's", `<button {...props}>Add</button>`],
    ["a dialog without a field", `<DialogContent>${SAVE}</DialogContent>`],
    [
      "a field that takes Enter from its form",
      `<Input onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); add(); } }} />`,
    ],
    [
      "another key",
      `<Input onKeyDown={(e) => { if (e.key === "Escape") close(); }} />`,
    ],
  ])("allows %s", async (_, element) => {
    expect(await lintElement(element)).toEqual([]);
  });
});

describe("the marked field lint", () => {
  it.each([
    ["a mark alone", `<Input aria-invalid={Boolean(list)} />`],
    [
      "a mark beside its help alone",
      `<Input aria-invalid={Boolean(list)} aria-describedby="name-help" />`,
    ],
    [
      "help with an id of its own alone",
      "<Input aria-invalid={Boolean(list)} aria-describedby={`${box}-help`} />",
    ],
    ["a component's own mark", `<Combobox ariaInvalid={Boolean(list)} />`],
    ["a shared field's own mark", `<DiskSizeControl invalid={list} />`],
  ])("refuses %s", async (_, element) => {
    expect(await lintElement(element)).toEqual(["no-restricted-syntax"]);
  });

  it.each([
    [
      "the reason while it is wrong",
      `<Input aria-invalid={list} aria-describedby={list ? "name-error" : undefined} />`,
    ],
    [
      "the help and the reason",
      "<Input aria-invalid={list} aria-describedby={`name-help${list ? ' name-error' : ''}`} />",
    ],
    [
      "ids put together elsewhere",
      `<Combobox ariaInvalid={list} ariaDescribedBy={box} />`,
    ],
    [
      "a shared field told both",
      `<DiskSizeControl invalid={list} describedBy={box} />`,
    ],
    ["a field without a mark", `<Input aria-describedby="name-help" />`],
    ["an icon", `<ImageCheckIcon invalid={list} />`],
  ])("allows %s", async (_, element) => {
    expect(await lintElement(element)).toEqual([]);
  });
});

describe("the unmarked field lint", () => {
  const REASON = `{list ? <p role="alert">{list}</p> : null}`;
  const SELECT = `<Select value={box}><SelectTrigger id="site" /></Select>`;
  const MARKED = `aria-invalid={Boolean(list)} aria-describedby={list ? "e" : undefined}`;

  it.each([
    ["a reason beside a field", `<div><Input value={box} />${REASON}</div>`],
    [
      "a reason drawn with &&",
      `<div><Combobox />{list && <p role="alert" />}</div>`,
    ],
    ["a reason beside a select", `<div>${SELECT}${REASON}</div>`],
    [
      "one beside a select, where the other branch is marked",
      `<div>{box ? ${SELECT} : <Input ${MARKED} />}${REASON}</div>`,
    ],
  ])("refuses %s", async (_, element) => {
    expect(await lintElement(element)).toEqual(["no-restricted-syntax"]);
  });

  it.each([
    ["a marked field", `<div><Input ${MARKED} />${REASON}</div>`],
    [
      "a field that is given its marks",
      `<div><Input {...box} />${REASON}</div>`,
    ],
    [
      "a form's reason outside the field's group",
      `<form><div><Input value={box} /></div>${REASON}</form>`,
    ],
    [
      "help beside a field",
      `<div><Input />{list ? <p>{list}</p> : null}</div>`,
    ],
  ])("allows %s", async (_, element) => {
    expect(await lintElement(element)).toEqual([]);
  });
});

import { resolve } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";

// `yarn lint` refuses a button that empties a search (w3-routine/338), loads
// more rows or clears filters (w3-routine/343) and leaves the keyboard on no
// element: these ask ESLint itself, with the real config. The fixture is not
// on disk, so the type-aware rules are off.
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
    ["resetFilters", `<button>{t("metrics.projectResetFilters")}</button>`],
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

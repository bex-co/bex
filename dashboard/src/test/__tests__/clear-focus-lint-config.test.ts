import { resolve } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";

// `yarn lint` refuses a button that empties a search and leaves the keyboard
// on no element (w3-routine/338): these ask ESLint itself, with the real
// config. The fixture is not on disk, so the type-aware rules are off.
const FIXTURE = "src/features/clear-focus-fixture.tsx";
const eslint = new ESLint({
  cwd: resolve(import.meta.dirname, "../../.."),
  overrideConfig: { ...tseslint.configs.disableTypeChecked, files: [FIXTURE] },
});

async function lint(handler: string) {
  const [result] = await eslint.lintText(
    `export function Fixture({ setSearch, setFilters, box, focusNext }) {
  return <button type="button" ${handler}>Reset</button>;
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

import ts from "typescript";
import { describe, expect, it } from "vitest";
import { importedFile, parseSource, readSources } from "@/test/source-tree";

/**
 * A module the client entry imports is in the entry chunk whole, with all it
 * imports: the frame of an IP rule's row brought the rules' editor with it,
 * and one set of service types the whole New Build Source form
 * (w3-routine/362). Every page downloads that before it can hydrate.
 *
 * This guard follows, statement by statement, what the shell, the route files
 * and their loading frames use. A module they take a name from may bring at
 * most LIMIT characters of source they do not use, its own and its imports'.
 * That is 1.5 to 2 KiB of the chunk, whose whole size `yarn test:built-server`
 * limits.
 */
const LIMIT = 16_000;

/** A name of a module; "*" for all of it. */
type Taken = readonly [path: string, name: string];

interface Module {
  /** What each top-level or exported name is: a statement, or taken. */
  names: Map<string, ts.Statement | Taken>;
  /** The modules an `export * from` passes on. */
  stars: string[];
  /** What runs as the module loads. */
  onLoad: (ts.Statement | Taken)[];
}

function readModule(path: string, sources: Map<string, string>): Module {
  const module: Module = { names: new Map(), stars: [], onLoad: [] };
  const { names, stars, onLoad } = module;
  const resolve = (specifier: ts.Expression) =>
    importedFile(path, (specifier as ts.StringLiteral).text, sources);
  for (const statement of parseSource(path, sources.get(path)!).statements) {
    if (ts.isImportDeclaration(statement)) {
      const from = resolve(statement.moduleSpecifier);
      const clause = statement.importClause;
      if (!from || clause?.isTypeOnly) continue;
      if (!clause) onLoad.push([from, "*"]);
      if (clause?.name) names.set(clause.name.text, [from, "default"]);
      const named = clause?.namedBindings;
      if (named && ts.isNamespaceImport(named)) {
        names.set(named.name.text, [from, "*"]);
      } else if (named) {
        for (const { isTypeOnly, propertyName, name } of named.elements) {
          if (!isTypeOnly)
            names.set(name.text, [from, (propertyName ?? name).text]);
        }
      }
    } else if (ts.isExportDeclaration(statement)) {
      const { moduleSpecifier } = statement;
      const from = moduleSpecifier ? resolve(moduleSpecifier) : path;
      if (!from || statement.isTypeOnly) continue;
      if (!statement.exportClause) stars.push(from);
      else if (ts.isNamedExports(statement.exportClause)) {
        for (const { propertyName, name } of statement.exportClause.elements) {
          const source = (propertyName ?? name).text;
          if (from !== path || source !== name.text) {
            names.set(name.text, [from, source]);
          }
        }
      }
    } else if (ts.isVariableStatement(statement)) {
      const declare = (name: ts.BindingName) => {
        if (ts.isIdentifier(name)) names.set(name.text, statement);
        else {
          for (const element of name.elements) {
            if (ts.isBindingElement(element)) declare(element.name);
          }
        }
      };
      statement.declarationList.declarations.forEach(({ name }) =>
        declare(name),
      );
    } else if (ts.isExportAssignment(statement)) {
      names.set("default", statement);
    } else if (
      ts.isFunctionDeclaration(statement) ||
      ts.isClassDeclaration(statement) ||
      ts.isEnumDeclaration(statement)
    ) {
      if (statement.name) names.set(statement.name.text, statement);
      if (
        ts
          .getModifiers(statement)
          ?.some((m) => m.kind === ts.SyntaxKind.DefaultKeyword)
      ) {
        names.set("default", statement);
      }
    } else if (ts.isExpressionStatement(statement)) {
      onLoad.push(statement);
    }
  }
  return module;
}

/** The route options the router plugin moves into chunks of their own
 *  (`defaultBehavior` in vite.config.ts). A route with `codeSplitGroupings`
 *  moves its pending frame with its page. */
function isSplitOff(path: string, node: ts.Node): boolean {
  return (
    path.startsWith("routes/") &&
    path !== "routes/__root.tsx" &&
    ts.isPropertyAssignment(node) &&
    (/^(component|errorComponent|notFoundComponent)$/.test(
      node.name.getText(),
    ) ||
      (node.name.getText() === "pendingComponent" &&
        node.getSourceFile().text.includes("codeSplitGroupings")))
  );
}

/** What each module the entry takes from brings that the entry does not use,
 *  the most first. */
function broughtUnused(sources: Map<string, string>) {
  const modules = new Map<string, Module>();
  const moduleAt = (path: string) => {
    const known = modules.get(path);
    if (known) return known;
    const read = readModule(path, sources);
    modules.set(path, read);
    return read;
  };

  /** Every statement these names use, through every import. */
  const used = (starts: Taken[]) => {
    const statements = new Set<ts.Statement>();
    const followed = new Set<string>();
    const follow = (path: string, what: ts.Statement | Taken | undefined) => {
      if (!what) return;
      if ("kind" in what) {
        if (statements.has(what)) return;
        statements.add(what);
        const visit = (node: ts.Node) => {
          if (ts.isTypeNode(node) || isSplitOff(path, node)) return;
          if (ts.isIdentifier(node)) {
            follow(path, moduleAt(path).names.get(node.text));
          }
          ts.forEachChild(node, visit);
        };
        visit(what);
        return;
      }
      const [from, name] = what;
      if (followed.has(`${from} ${name}`)) return;
      followed.add(`${from} ${name}`);
      const { names, stars, onLoad } = moduleAt(from);
      for (const loaded of onLoad) follow(from, loaded);
      if (name === "*") for (const each of names.values()) follow(from, each);
      else follow(from, names.get(name));
      if (!names.has(name))
        for (const star of stars) follow(star, [star, name]);
    };
    for (const start of starts) follow(start[0], start);
    return statements;
  };

  const routes = [...sources.keys()].filter((path) =>
    path.startsWith("routes/"),
  );
  const entry = used([
    ["router.tsx", "*"],
    ...routes.map((path): Taken => [path, "Route"]),
  ]);
  return [...modules.keys()]
    .filter((path) => !path.startsWith("routes/"))
    .map((path) => {
      const unused = [...used([[path, "*"]])].filter(
        (each) => !entry.has(each),
      );
      const size = unused.reduce((sum, each) => sum + each.getText().length, 0);
      return { path, size };
    })
    .sort((a, b) => b.size - a.size);
}

describe("what the client entry's imports bring with them", () => {
  it("holds no module that brings a page's own code into the entry chunk", () => {
    const offenders = broughtUnused(readSources())
      .filter(({ size }) => size > LIMIT)
      .map(
        ({ path, size }) =>
          `${path} brings ${size} characters the entry does not use: move what the entry takes from it into a module of its own`,
      );
    expect(offenders).toEqual([]);
  });

  it("counts what a frame's import brings, and not what the frame uses or a page loads", () => {
    const editor = "export function Editor() { return validate(); }";
    const validate = "export function validate() { return 1; }";
    const sources = new Map([
      ["router.tsx", ""],
      [
        "routes/rules.tsx",
        `import { RowFrame } from "@/rules/editor";
         import { Page } from "@/rules/page";
         export const Route = createFileRoute("/rules")({
           pendingComponent: RowFrame,
           component: Page,
         });`,
      ],
      [
        "rules/editor.tsx",
        `import { validate } from "./validate";
         import { ROW } from "./row";
         export function RowFrame() { return ROW; }
         ${editor}`,
      ],
      ["rules/row.ts", `export const ROW = "row";`],
      ["rules/validate.ts", validate],
      ["rules/page.tsx", "export function Page() { return null; }"],
    ]);
    expect(broughtUnused(sources)).toEqual([
      { path: "rules/editor.tsx", size: editor.length + validate.length },
      { path: "router.tsx", size: 0 },
      { path: "rules/row.ts", size: 0 },
    ]);
  });
});

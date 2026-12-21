import { describe, it, expect } from "vitest";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import ts from "typescript";

/**
 * Route files must export only `Route` (and optional type-only exports).
 *
 * TanStack Router's code-splitter keeps every non-`Route` value export inside
 * the route's reference file, which `routeTree.gen.ts` imports eagerly into
 * the client entry chunk. Moving exported components and helpers into
 * `src/features/<area>/` lets TanStack emit a lazy `?tsr-split=component` chunk
 * and keeps ~200+ KiB gzip of page code (including `@tanstack/react-virtual`
 * and `react-hook-form`) out of the initial bundle (w36/m1146 t002).
 *
 * Define route-local helpers without `export`, or place shared components and
 * helpers in `src/features/` or `src/common/`.
 */
const ROUTES_DIR = join(import.meta.dirname, "..");

function hasExportModifier(node: ts.Node): boolean {
  if (!ts.canHaveModifiers(node)) return false;
  return (
    ts
      .getModifiers(node)
      ?.some((mod) => mod.kind === ts.SyntaxKind.ExportKeyword) ?? false
  );
}

/**
 * Returns every non-`Route` runtime value export in a route module's source.
 * Type-only exports (`export type`, `export interface`, `export { type Foo }`)
 * emit zero runtime JS and are allowed.
 */
function findNonRouteValueExports(
  src: string,
  fileName = "route.tsx",
): string[] {
  const sf = ts.createSourceFile(
    fileName,
    src,
    ts.ScriptTarget.Latest,
    false,
    ts.ScriptKind.TSX,
  );
  const found: string[] = [];

  for (const stmt of sf.statements) {
    if (ts.isExportAssignment(stmt)) {
      found.push("default");
      continue;
    }

    if (ts.isExportDeclaration(stmt)) {
      if (stmt.isTypeOnly) continue;
      if (!stmt.exportClause) {
        found.push("*");
      } else if (ts.isNamespaceExport(stmt.exportClause)) {
        found.push(`* as ${stmt.exportClause.name.text}`);
      } else if (ts.isNamedExports(stmt.exportClause)) {
        for (const el of stmt.exportClause.elements) {
          if (el.isTypeOnly) continue;
          if (el.name.text !== "Route") found.push(el.name.text);
        }
      }
      continue;
    }

    if (!hasExportModifier(stmt)) continue;

    if (ts.isInterfaceDeclaration(stmt) || ts.isTypeAliasDeclaration(stmt)) {
      continue;
    }

    if (ts.isFunctionDeclaration(stmt) || ts.isClassDeclaration(stmt)) {
      const name = stmt.name?.text ?? "default";
      if (name !== "Route") found.push(name);
      continue;
    }

    if (ts.isEnumDeclaration(stmt)) {
      if (stmt.name.text !== "Route") found.push(stmt.name.text);
      continue;
    }

    if (ts.isVariableStatement(stmt)) {
      for (const decl of stmt.declarationList.declarations) {
        if (ts.isIdentifier(decl.name)) {
          if (decl.name.text !== "Route") found.push(decl.name.text);
        } else {
          found.push(decl.name.getText(sf));
        }
      }
    }
  }

  return found;
}

function routeFiles(): string[] {
  return readdirSync(ROUTES_DIR)
    .filter((f) => f.endsWith(".tsx"))
    .sort();
}

describe("route files export only Route", () => {
  it("no route module exports any non-Route value", () => {
    const offenders = routeFiles().flatMap((file) =>
      findNonRouteValueExports(
        readFileSync(join(ROUTES_DIR, file), "utf8"),
        file,
      ).map((name) => `${file} ${name}`),
    );
    expect(offenders).toEqual([]);
  });

  it("catches non-Route value exports regardless of suffix while allowing Route and types", () => {
    const sample = `
      export interface RouteSearch { q?: string }
      export type RouteMode = "a" | "b";
      export type { Foo } from "./foo";
      export { type Bar } from "./bar";
      export const Route = {};
      export function AgentSessionsPageContent() { return null; }
      export function ServiceDiskTab() { return null; }
      export const routeHelper = () => 1;
      export class HelperClass {}
      export { something, type IgnoredType };
      export default function Fallback() { return null; }
    `;
    expect(findNonRouteValueExports(sample)).toEqual([
      "AgentSessionsPageContent",
      "ServiceDiskTab",
      "routeHelper",
      "HelperClass",
      "something",
      "Fallback",
    ]);
  });

  it("guards a non-empty set of route files", () => {
    // Keep the assertion above from passing vacuously if the glob breaks.
    expect(routeFiles().length).toBeGreaterThan(20);
  });
});

import { describe, expect, it } from "vitest";
import { buildSchema, parse, Source, type DocumentNode } from "graphql";
import { readRepoText } from "@/test/go-source";
import { documentProblems } from "../../../codegen";

/**
 * What codegen refuses, which is how a document bex-api would refuse never
 * ships: every command generates first, so a query for a field or an argument
 * the server lacks stops the type check, the tests and the build. It used to
 * fail only in production (w1/116's `Cannot query field "undeployedChanges"`,
 * from a deploy skew). The schema is the Go test's golden SDL, which fails when
 * the served schema changes without it, so a backend change and this check meet
 * in one commit. After an intended change to the API, regenerate it:
 *
 *   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/api -run TestGraphQLSchemaMatchesTheGolden
 *
 * (from lego/backend).
 */
const schema = buildSchema(
  readRepoText("lego/backend/internal/api/testdata/schema.graphql"),
);

function documentOf(text: string): DocumentNode {
  return parse(new Source(text, "probe.graphql"));
}

describe("the schema check", () => {
  it("refuses a field the server lacks", () => {
    expect(
      documentProblems(schema, [documentOf("query { noSuchField { id } }")]),
    ).toEqual([expect.stringContaining('Cannot query field "noSuchField"')]);
  });

  it("refuses an argument the server lacks", () => {
    const query = schema.getQueryType()!;
    const [name] = Object.keys(query.getFields());
    expect(
      documentProblems(schema, [documentOf(`query { ${name}(noSuchArg: 1) }`)]),
    ).toEqual(
      expect.arrayContaining([
        expect.stringContaining('Unknown argument "noSuchArg"'),
      ]),
    );
  });

  it("refuses a missing required argument", () => {
    const field = Object.values(schema.getQueryType()!.getFields()).find((f) =>
      f.args.some(
        (a) => a.type.toString().endsWith("!") && a.defaultValue === undefined,
      ),
    )!;
    expect(
      documentProblems(schema, [
        documentOf(`query { ${field.name} { __typename } }`),
      ]),
    ).toEqual(
      expect.arrayContaining([
        expect.stringContaining("is required, but it was not provided"),
      ]),
    );
  });

  it("refuses a fragment on a type the server lacks", () => {
    expect(
      documentProblems(schema, [
        documentOf("fragment F on NoSuchType { id }\nquery { __typename }"),
      ]),
    ).toEqual(
      expect.arrayContaining([
        expect.stringContaining('Unknown type "NoSuchType"'),
      ]),
    );
  });

  it("names the operation, the file and the line of a refused document", () => {
    const bad = parse(
      new Source(
        "query Fine { __typename }\n\nquery Probe { noSuchField }",
        "feature/api/probe.graphql",
      ),
    );
    const [problem, ...others] = documentProblems(schema, [bad]);
    expect(others).toEqual([]);
    expect(problem).toMatch(/^Probe: Cannot query field "noSuchField"/);
    expect(problem).toContain("feature/api/probe.graphql:3:15");
  });
});

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { Kind, parse, visit } from "graphql";

const source = readFileSync(
  join(__dirname, "../api/resource-actions.graphql"),
  "utf8",
);

function selectedFields(operation: string): string[] {
  const fields: string[] = [];
  for (const definition of parse(source).definitions) {
    if (
      definition.kind === Kind.OPERATION_DEFINITION &&
      definition.name?.value === operation
    ) {
      visit(definition, {
        Field: (node) => void fields.push(node.name.value),
      });
    }
  }
  return [...new Set(fields)].sort();
}

describe("mobile resource-action GraphQL documents (w6/m141/t001)", () => {
  it("exposes the four projections with the minimum decision fields", () => {
    const cases: [string, string][] = [
      ["MobileServerActions", "serverActions"],
      ["MobileDeployActions", "deployActions"],
      ["MobileDatabaseActions", "databaseActions"],
      ["MobileKeyValueActions", "keyValueActions"],
    ];
    for (const [operation, root] of cases) {
      expect(selectedFields(operation)).toEqual(
        ["action", "outcome", "precondition", "reason", root].sort(),
      );
    }
  });

  // Without ownerId the server picks a workspace, and app 0.3.1 lost every
  // action outside the default one that way (w42-routine/m1).
  it("names the workspace on screen in every projection", () => {
    const projections: string[] = [];
    visit(parse(source), {
      OperationDefinition: (operation) => {
        const owner = operation.variableDefinitions?.find(
          (variable) => variable.variable.name.value === "ownerId",
        );
        expect(owner?.type.kind).toBe(Kind.NON_NULL_TYPE);
        for (const field of operation.selectionSet.selections) {
          if (field.kind !== Kind.FIELD) continue;
          projections.push(field.name.value);
          expect(
            field.arguments?.some(
              (argument) =>
                argument.name.value === "ownerId" &&
                argument.value.kind === Kind.VARIABLE &&
                argument.value.name.value === "ownerId",
            ),
          ).toBe(true);
        }
      },
    });
    expect(projections.sort()).toEqual([
      "databaseActions",
      "deployActions",
      "keyValueActions",
      "serverActions",
    ]);
  });

  it("selects no sensitive or configuration fields", () => {
    const selected = new Set(
      [
        "MobileServerActions",
        "MobileDeployActions",
        "MobileDatabaseActions",
        "MobileKeyValueActions",
      ].flatMap(selectedFields),
    );
    for (const forbidden of [
      "connectionString",
      "connectionInfo",
      "password",
      "envVar",
      "confirm",
      "scope",
      "billing",
      "secret",
    ]) {
      expect(selected.has(forbidden)).toBe(false);
    }
  });
});

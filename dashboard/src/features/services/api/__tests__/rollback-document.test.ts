import { print } from "graphql";
import { describe, expect, it } from "vitest";
import { RollbackServiceDocument } from "@/graphql/definitions";

// w1/m152 t009, w41/004: Render turns auto-deploy off for every rollback, from
// its dashboard and its API alike, and bex-api now does whatever the argument
// says. The dashboard still asks, so a dashboard served ahead of that bex-api
// keeps a rollback from being undone by the next push.
describe("RollbackService document", () => {
  it("asks bex-api to turn auto-deploy off", () => {
    expect(print(RollbackServiceDocument)).toMatch(
      /rollbackService\([^)]*disableAutoDeploy:\s*true/,
    );
  });
});

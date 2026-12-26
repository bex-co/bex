import { describe, expect, it } from "vitest";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  githubCliAutomationsErrorKey,
  githubCliErrorKey,
  githubCliMandatoryErrorKey,
  idleTimeoutErrorKey,
  modelKeyErrorKey,
  saveErrorFrom,
} from "../environment";
import { buildNowRefusal } from "../repo-environment-builds";
import { repoEnvironmentErrorKey } from "../repo-environments";
import { secretErrorKey } from "../secrets";
import { skillErrorKey } from "../skills";

// Each section words its own failed save. A save that ran out of time may have
// been made, so none of them says "Couldn't save".
describe("a save that may have gone through", () => {
  const unknown = codedGraphQLError("WRITE_OUTCOME_UNKNOWN");

  it.each([
    ["agent settings", (err: unknown) => saveErrorFrom(err)],
    ["model key", modelKeyErrorKey],
    ["GitHub CLI", githubCliErrorKey],
    ["GitHub CLI mandatory", githubCliMandatoryErrorKey],
    ["GitHub CLI automations", githubCliAutomationsErrorKey],
    ["idle timeout", idleTimeoutErrorKey],
    ["build now", (err: unknown) => buildNowRefusal(err).key],
    ["repo environment", repoEnvironmentErrorKey],
    ["secret", secretErrorKey],
    ["skill", skillErrorKey],
  ])("is not called a failure: %s", (name, wording) => {
    expect(wording(unknown)).toEqual(
      name === "agent settings"
        ? { field: "form", key: "common.outcomeUnknown" }
        : "common.outcomeUnknown",
    );
  });
});

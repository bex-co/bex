import { ApolloLink, execute, gql } from "@apollo/client";
import { of } from "rxjs";
import {
  createAccessLink,
  installAccessCheck,
  OPERATION_ACCESS,
} from "../access-link";
import { dataBoundary } from "../data-boundary";
import {
  CAPABILITY_ACTIONS,
  type CapabilityAction,
} from "../../../features/capabilities/capability-policy";

/** Sends one operation through the link: "sent", or why it was refused. */
function send(
  name: string,
  granted: readonly CapabilityAction[],
  signal?: AbortSignal,
) {
  const uninstall = installAccessCheck((action) => granted.includes(action));
  let outcome = "";
  const link = ApolloLink.from([
    createAccessLink(),
    new ApolloLink(() => of({ data: {} })),
  ]);
  execute(
    link,
    {
      query: gql(`query ${name} { __typename }`),
      context: {
        boundaryGeneration: dataBoundary.getGeneration(),
        fetchOptions: { signal },
      },
    },
    { client: {} as never },
  ).subscribe({
    next: () => (outcome = "sent"),
    error: (error: Error) =>
      (outcome = error.name === "AbortError" ? error.name : error.message),
  });
  uninstall();
  return outcome;
}
const refused = "mobile access is not currently verified";
const everything = Object.keys(OPERATION_ACCESS);

describe("operation access", () => {
  it("refuses each operation while its own permission alone is unconfirmed", () => {
    for (const name of everything) {
      const needed = OPERATION_ACCESS[name];
      const others = CAPABILITY_ACTIONS.filter((action) => action !== needed);
      expect([name, send(name, others)]).toEqual([
        name,
        needed === null ? "sent" : refused,
      ]);
      if (needed) expect([name, send(name, [needed])]).toEqual([name, "sent"]);
    }
  });

  it("sends no operation whose signal was aborted, whatever it needs", () => {
    const caller = new AbortController();
    for (const name of everything)
      expect(send(name, CAPABILITY_ACTIONS, caller.signal)).toBe("sent");
    caller.abort();
    for (const name of everything)
      expect(send(name, CAPABILITY_ACTIONS, caller.signal)).toBe("AbortError");
  });

  it("asks for the permission bex-api checks", () => {
    const all = (needed: CapabilityAction) =>
      everything.filter((name) => OPERATION_ACCESS[name] === needed).sort();
    expect(all("can_view_billing")).toEqual(["MobileUsageGlance"]);
    expect(all("can_view_activity")).toEqual([
      "MobileCronRuns",
      "MobileDeployHistory",
      "MobileKeyValueInsights",
      "MobileMetricSnapshot",
      "MobilePostgresCapacity",
      "MobileServiceEvents",
    ]);
    expect(all("can_create")).toEqual([
      "MobileAgentRepos",
      "MobileCreateAgentSession",
    ]);
  });

  it("never sends an operation it does not know", () => {
    expect(send("MobileSomethingNew", CAPABILITY_ACTIONS)).toBe(
      "MobileSomethingNew is not in OPERATION_ACCESS",
    );
    expect(send("toString", CAPABILITY_ACTIONS)).toBe(
      "toString is not in OPERATION_ACCESS",
    );
  });
});

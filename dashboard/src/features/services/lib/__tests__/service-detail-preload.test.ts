import { describe, expect, it } from "vitest";
import type { ParsedLocation } from "@tanstack/react-router";
import { ServerDocument } from "@/graphql/definitions";
import { loadServiceDetail } from "@/features/services/lib/service-detail-loader";
import { fakeBexApi, type Answers } from "@/test/fake-bex-api";

/** Hovering a link preloads the route of the page already open (w39/m1). */
describe("a preload of the service already on screen", () => {
  it.each(["refuse", "fail"] as const)(
    "caches no null over it when the read is answered with %s",
    async (failure) => {
      const answers: Record<string, Answers | "fail" | "refuse"> = {
        Server: {
          server: {
            __typename: "Service",
            id: "srv-1",
            name: "web",
            type: "web_service",
          },
        },
      };
      const { client } = fakeBexApi(answers);
      const load = (cause: "enter" | "preload") =>
        loadServiceDetail(
          client as never,
          "srv-1",
          "/services",
          { pathname: "/services/srv-1" } as ParsedLocation,
          cause,
        );
      expect((await load("enter")).state).toBe("ready");

      answers.Server = failure;
      expect((await load("preload")).state).not.toBe("ready");
      expect(
        client.readQuery({
          query: ServerDocument,
          variables: { id: "srv-1" },
        })?.server?.name,
      ).toBe("web");
    },
  );
});

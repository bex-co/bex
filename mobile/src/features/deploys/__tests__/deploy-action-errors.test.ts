import {
  DeployMutationFailure,
  mapDeployActionError,
} from "../deploy-action-errors";

describe("deploy action error mapping", () => {
  it("maps server conflict and authorization errors as deterministic refusals", () => {
    const conflict = mapDeployActionError({
      statusCode: 409,
      message: "deploy is already live",
    });
    expect(conflict.code).toBe("conflict");
    expect(conflict.delivery).toBe("rejected_by_server");
    expect(conflict.refreshRequired).toBe(true);

    const forbidden = mapDeployActionError(new Error("forbidden"));
    expect(forbidden.code).toBe("forbidden");
    expect(forbidden.retry).toBe("none");
  });

  it("treats a timeout after send as possibly committed and never safe to retry", () => {
    const mapped = mapDeployActionError(
      new DeployMutationFailure(
        "mutation timed out",
        "possibly_sent",
        Object.assign(new Error("request timeout"), { name: "AbortError" }),
      ),
    );
    expect(mapped.code).toBe("timeout");
    expect(mapped.delivery).toBe("possibly_committed");
    expect(mapped.refreshRequired).toBe(true);
    expect(mapped.retry).toBe("after_refresh");
  });

  it("allows a new confirmation only when the transport proves nothing was sent", () => {
    const mapped = mapDeployActionError(
      new DeployMutationFailure("offline", "not_sent", new Error("offline")),
    );
    expect(mapped.code).toBe("network");
    expect(mapped.delivery).toBe("not_sent");
    expect(mapped.retry).toBe("safe");
  });
});

describe("deploy action error characterization", () => {
  it("maps every remaining code to its deterministic outcome", () => {
    const notFound = mapDeployActionError({ statusCode: 404 });
    expect(notFound.code).toBe("not_found");
    expect(notFound.delivery).toBe("rejected_by_server");
    expect(notFound.refreshRequired).toBe(true);
    expect(notFound.retry).toBe("after_refresh");

    const invalid = mapDeployActionError(new Error("bad request body"));
    expect(invalid.code).toBe("invalid_request");
    expect(invalid.delivery).toBe("rejected_by_server");
    expect(invalid.refreshRequired).toBe(false);
    expect(invalid.retry).toBe("none");

    const unavailable = mapDeployActionError({ status: 503 });
    expect(unavailable.code).toBe("unavailable");
    expect(unavailable.delivery).toBe("possibly_committed");
    expect(unavailable.refreshRequired).toBe(true);
    expect(unavailable.retry).toBe("after_refresh");
  });

  it("reads numeric status from any of the three fields, including strings", () => {
    expect(mapDeployActionError({ code: "429" }).code).toBe("unavailable");
    expect(mapDeployActionError({ status: 500 }).code).toBe("unavailable");
    expect(
      mapDeployActionError({ networkError: { statusCode: 401 } }).code,
    ).toBe("forbidden");
  });

  it("joins GraphQL errors and matches on the joined message", () => {
    const mapped = mapDeployActionError({
      graphQLErrors: [{ message: "forbidden" }, { message: "nope" }],
    });
    expect(mapped.code).toBe("forbidden");
    expect(mapped.message).toBe("forbidden; nope");
  });

  it("prefers the earlier ladder arm when several match", () => {
    expect(
      mapDeployActionError({ statusCode: 403, message: "request timed out" })
        .code,
    ).toBe("forbidden");
    expect(
      mapDeployActionError({ statusCode: 409, message: "deploy not found" })
        .code,
    ).toBe("conflict");
    expect(
      mapDeployActionError({ statusCode: 404, message: "request timeout" })
        .code,
    ).toBe("not_found");
    expect(
      mapDeployActionError({ statusCode: 400, message: "forbidden" }).code,
    ).toBe("forbidden");
    expect(
      mapDeployActionError({ statusCode: 503, message: "not found" }).code,
    ).toBe("not_found");
    expect(
      mapDeployActionError(
        Object.assign(new Error("boom"), {
          name: "AbortError",
          statusCode: 500,
        }),
      ).code,
    ).toBe("timeout");
  });

  it("treats a plain error as possibly sent", () => {
    const mapped = mapDeployActionError(new Error("boom"));
    expect(mapped.code).toBe("network");
    expect(mapped.delivery).toBe("possibly_committed");
    expect(mapped.refreshRequired).toBe(true);
    expect(mapped.retry).toBe("after_refresh");
  });

  it("keeps a proven-unsent timeout safe to retry without refresh", () => {
    const mapped = mapDeployActionError(
      new DeployMutationFailure(
        "timed out",
        "not_sent",
        new Error("timed out"),
      ),
    );
    expect(mapped.code).toBe("timeout");
    expect(mapped.delivery).toBe("not_sent");
    expect(mapped.refreshRequired).toBe(false);
    expect(mapped.retry).toBe("safe");
  });

  it("matches the already-terminal wording as a conflict", () => {
    const mapped = mapDeployActionError(new Error("deploy already terminal"));
    expect(mapped.code).toBe("conflict");
    expect(mapped.delivery).toBe("rejected_by_server");
  });
});

import { getEventListeners } from "node:events";
import { mock } from "node:test";

import {
  REQUEST_LIMIT_MS,
  RequestTimeoutError,
  withinTimeLimit,
} from "../time-limit";

const outcome = (promise: Promise<unknown>) =>
  promise.then(
    (value) => value,
    (error: unknown) => error,
  );

describe("withinTimeLimit", () => {
  beforeEach(() => mock.timers.enable({ apis: ["setTimeout"] }));
  afterEach(() => mock.timers.reset());

  it("aborts a request at the limit, also one that ignores the abort", async () => {
    let signal!: AbortSignal;
    const result = outcome(
      withinTimeLimit((given) => {
        signal = given;
        return new Promise(() => undefined);
      }),
    );
    mock.timers.tick(REQUEST_LIMIT_MS - 1);
    expect(signal.aborted).toBe(false);
    mock.timers.tick(1);
    expect(signal.aborted).toBe(true);
    expect((await result) instanceof RequestTimeoutError).toBe(true);
  });

  it("hands on the answer or the failure, and leaves nothing behind", async () => {
    const caller = new AbortController();
    const refused = new Error("refused");
    const signals: AbortSignal[] = [];
    const run = (answer: Promise<string>, signal?: AbortSignal) =>
      outcome(
        withinTimeLimit(
          (given) => {
            signals.push(given);
            return answer;
          },
          { signal },
        ),
      );
    expect(await run(Promise.resolve("answer"))).toBe("answer");
    expect(await run(Promise.reject(refused))).toBe(refused);
    expect(await run(Promise.resolve("answer"), caller.signal)).toBe("answer");
    expect(getEventListeners(caller.signal, "abort").length).toBe(0);
    // A timer that was left would abort these now.
    mock.timers.tick(REQUEST_LIMIT_MS);
    expect(signals.map(({ aborted }) => aborted)).toEqual([
      false,
      false,
      false,
    ]);
  });

  it("aborts the request together with its caller", async () => {
    const caller = new AbortController();
    const canceled = new Error("canceled");
    const result = outcome(
      withinTimeLimit(
        (signal) =>
          new Promise((_, reject) =>
            signal.addEventListener("abort", () => reject(canceled)),
          ),
        { signal: caller.signal },
      ),
    );
    caller.abort();
    expect(await result).toBe(canceled);
  });
});

import {
  classifyLogError,
  maxPendingFrameBytes,
  SSEParser,
} from "../sse-parser";

describe("SSEParser", () => {
  it("parses lines split across arbitrary network chunks", () => {
    const subject = new SSEParser();
    expect(subject.feed('data: {"id":"a","message":"he')).toEqual([]);
    const events = subject.feed(
      'llo","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n',
    );
    expect(events).toEqual([
      {
        type: "line",
        line: {
          id: "a",
          message: "hello",
          timestamp: "2026-08-02T00:00:00Z",
          labels: [],
        },
      },
    ]);
  });

  it("handles a CRLF event boundary split across chunks", () => {
    const subject = new SSEParser();
    expect(
      subject.feed(
        'data: {"id":"a","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\r',
      ),
    ).toEqual([]);
    expect(subject.feed("\n\r\n")[0].type).toBe("line");
  });

  it("surfaces terminal SSE errors instead of treating them as EOF", () => {
    const [event] = new SSEParser().feed(
      'event: error\ndata: "no active build is running"\n\n',
    );
    expect(event.type).toBe("error");
    if (event.type === "error") {
      expect(event.error.code).toBe("invalid_filter");
      expect(event.error.message).toBe("no active build is running");
    }
  });

  it("tells the end of a build's stream with no build running from a refusal", () => {
    // TestFollowBuildLogsNoActivePodIsNamedTerminalOutcome holds bex-api to
    // this frame.
    const [event] = new SSEParser().feed(
      'event: error\ndata: "no running build is available to follow"\n\n',
    );
    expect(event.type === "error" && event.error.code).toBe("no_build");
  });

  it("classifies the backend's explicit store-only refusal", () => {
    const error = classifyLogError(
      503,
      "request logs and structured log filters require the durable log store",
    );
    expect(error.code).toBe("store_unavailable");
  });

  it("drops an unterminated oversized frame instead of buffering it forever (round-9 #11)", () => {
    const subject = new SSEParser();
    // Feed a frame with no event boundary past the pending budget: the parser
    // must surface an error and reset, never keep accumulating the bytes.
    const events = subject.feed(
      "data: " + "x".repeat(maxPendingFrameBytes + 1),
    );
    expect(events.length).toBe(1);
    expect(events[0].type).toBe("error");
    // The reset is real: the very next frame parses cleanly.
    const next = subject.feed(
      'data: {"id":"b","message":"ok","timestamp":"2026-08-02T00:00:00Z","labels":[]}\n\n',
    );
    expect(next[0].type).toBe("line");
  });

  const frame = (id: string, message = "ok", labels: unknown = []) =>
    `data: ${JSON.stringify({ id, message, timestamp: "2026-08-02T00:00:00Z", labels })}\n\n`;
  const outcomes = (subject: SSEParser, chunk: string) =>
    subject
      .feed(chunk)
      .map((event) =>
        event.type === "line" ? event.line.id : event.error.message,
      );
  const OVERSIZED = "The log stream sent an oversized event frame.";

  it("holds every frame to the size limit, wherever it ends", () => {
    const long = "x".repeat(maxPendingFrameBytes);
    for (const [name, chunk] of [
      ["with its end", frame("big", long)],
      ["with its end, after another", frame("a") + frame("big", long)],
      ["without its end, after another", `${frame("a")}data: ${long}`],
    ]) {
      const subject = new SSEParser();
      const before = name.includes("after") ? ["a"] : [];
      expect(outcomes(subject, chunk)).toEqual([...before, OVERSIZED]);
      expect(outcomes(subject, frame("next"))).toEqual(["next"]);
    }
  });

  it("limits each frame, not the chunk they arrive in", () => {
    const half = "x".repeat(maxPendingFrameBytes / 2);
    expect(
      outcomes(
        new SSEParser(),
        frame("a", half) + frame("b", half) + frame("c", half),
      ),
    ).toEqual(["a", "b", "c"]);
  });

  it("takes only lines whose labels all have a name and a value", () => {
    for (const label of [null, "type", {}, { name: "type" }, { value: "app" }])
      expect(
        outcomes(
          new SSEParser(),
          frame("a", "ok", [{ name: "type", value: "app" }, label]),
        ),
      ).toEqual(["The log stream sent an invalid line."]);
    expect(
      outcomes(
        new SSEParser(),
        frame("a", "ok", [{ name: "type", value: "" }]),
      ),
    ).toEqual(["a"]);
  });
});

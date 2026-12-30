import { describe, it, expect } from "vitest";
import {
  logServerError,
  writeServerLog,
  type ServerLogWriter,
} from "../server-log";
import { withReportedRouteError } from "../report-route-error";
import { INVITE_LINK_PATHS } from "../invite-token";

function capture(): { lines: string[]; out: ServerLogWriter } {
  const lines: string[] = [];
  return {
    lines,
    out: {
      write(chunk: string) {
        lines.push(chunk);
      },
    },
  };
}

describe("writeServerLog (w4/m88)", () => {
  it("emits one JSON line with level and msg", () => {
    const { lines, out } = capture();
    writeServerLog({ level: "error", msg: "boom" }, out);
    expect(lines).toHaveLength(1);
    expect(lines[0].endsWith("\n")).toBe(true);
    expect(JSON.parse(lines[0]!)).toEqual({ level: "error", msg: "boom" });
  });

  it("includes path and status when provided", () => {
    const { lines, out } = capture();
    logServerError(
      { msg: "ssr_failed", path: "/auth/consent", status: 500 },
      out,
    );
    expect(JSON.parse(lines[0]!)).toEqual({
      level: "error",
      msg: "ssr_failed",
      path: "/auth/consent",
      status: 500,
    });
  });

  it("truncates oversized msg and path", () => {
    const { lines, out } = capture();
    writeServerLog(
      {
        level: "error",
        msg: "m".repeat(600),
        path: "/".padEnd(300, "p"),
      },
      out,
    );
    const parsed = JSON.parse(lines[0]!) as { msg: string; path: string };
    expect(parsed.msg.length).toBe(512);
    expect(parsed.msg.endsWith("…")).toBe(true);
    expect(parsed.path.length).toBe(256);
    expect(parsed.path.endsWith("…")).toBe(true);
  });

  it("writes an invite link's token as [token], in either letter case", () => {
    const token = "ab".repeat(16);
    for (const linkPath of Object.values(INVITE_LINK_PATHS)) {
      for (const sent of [token, token.toUpperCase()]) {
        const { lines, out } = capture();
        logServerError(
          { msg: "ssr_failed", path: `${linkPath}/${sent}`, status: 500 },
          out,
        );
        expect(lines[0]).not.toContain(sent);
        expect(JSON.parse(lines[0]!)).toMatchObject({
          path: `${linkPath}/[token]`,
        });
      }
    }
  });

  it("masks a token before it truncates the path, leaving none of it", () => {
    const token = "cd".repeat(16);
    const { lines, out } = capture();
    writeServerLog(
      {
        level: "error",
        msg: "x",
        path: `/${"p".repeat(220)}${INVITE_LINK_PATHS.workspace}/${token}/${"q".repeat(40)}`,
      },
      out,
    );
    const { path } = JSON.parse(lines[0]!) as { path: string };
    expect(path).toHaveLength(256);
    expect(path).toContain("/[token]/");
    expect(path).not.toMatch(/cdcd/);
  });

  it("keeps a path that holds no token as it is", () => {
    for (const path of [
      "/services/srv-c185th5c2rvvnhbfiltg",
      "/services/srv-c185th5c2rvvnhbfiltg/deploys/0123456789abcdef0123456789abcdef01234567",
    ]) {
      const { lines, out } = capture();
      writeServerLog({ level: "error", msg: "x", path }, out);
      expect(JSON.parse(lines[0]!)).toMatchObject({ path });
    }
  });

  it("emits only level/msg/path/status keys (no secret-bearing fields)", () => {
    const { lines, out } = capture();
    writeServerLog({ level: "error", msg: "x", path: "/y", status: 500 }, out);
    const keys = Object.keys(JSON.parse(lines[0]!)).sort();
    expect(keys).toEqual(["level", "msg", "path", "status"]);
  });
});

describe("withReportedRouteError (w4/m88)", () => {
  it("rethrows after reporting", async () => {
    await expect(
      withReportedRouteError(async () => {
        throw new Error("consent_boom");
      }),
    ).rejects.toThrow("consent_boom");
  });

  it("returns the fn result on success without throwing", async () => {
    await expect(withReportedRouteError(async () => 42)).resolves.toBe(42);
  });
});

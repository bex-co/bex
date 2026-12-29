import { describe, expect, it } from "vitest";
import {
  buildFilterPatternError,
  healthCheckPathError,
  relativePathError,
  rootDirError,
} from "../build-settings-validation";

// w21/045: the vectors below are the server's. lego/backend/internal/store's
// TestRootDirProblemVectors pins the same table against RootDirProblem and
// NormalizeRootDir; change one and change the other.
const TOO_LONG = "services.buildPathTooLong";
const CONTROL = "services.buildPathControlChar";
const BACKSLASH = "services.buildPathBackslash";
const ABSOLUTE = "services.buildPathAbsolute";
const DOTDOT = "services.buildPathDotDot";
const EMPTY = "services.buildPathEmptySegment";

describe("Root Directory (judged after the server's normalization)", () => {
  it.each(["", "./", "./server", "server/", "a//b", "trail/", "a b", "a/./b"])(
    "accepts %j",
    (value) => {
      expect(rootDirError(value)).toBeNull();
    },
  );

  it.each([
    ["/abs", ABSOLUTE],
    ["../x", DOTDOT],
    ["a/../../b", DOTDOT],
    ["a/../b", DOTDOT],
    ["src\\app", BACKSLASH],
    ["a\tb", CONTROL],
    ["a\nb", CONTROL],
    ["a".repeat(513), TOO_LONG],
    // 171 Chinese characters are 513 bytes.
    ["中".repeat(171), TOO_LONG],
  ])("refuses %j", (value, reason) => {
    expect(rootDirError(value)).toBe(reason);
  });

  it("accepts a value at the byte limit", () => {
    expect(rootDirError("a".repeat(512))).toBeNull();
    expect(rootDirError("中".repeat(170))).toBeNull();
  });

  it("judges the trimmed value, as the dashboard sends it", () => {
    expect(rootDirError("  server  ")).toBeNull();
    expect(rootDirError("  ../x ")).toBe(DOTDOT);
  });
});

describe("Dockerfile Path (judged as typed)", () => {
  it.each(["", ".", "./Dockerfile", "docker/Dockerfile", "a b", "ctx"])(
    "accepts %j",
    (value) => {
      expect(relativePathError(value)).toBeNull();
    },
  );

  it.each([
    ["../Dockerfile", DOTDOT],
    ["../ctx", DOTDOT],
    ["/Dockerfile", ABSOLUTE],
    ["docker\\Dockerfile", BACKSLASH],
    // No normalization here: an empty segment is refused, where the Root
    // Directory would drop it.
    ["a//b", EMPTY],
    ["docker/", EMPTY],
    ["./", EMPTY],
    ["a".repeat(513), TOO_LONG],
    ["a\u0000b", CONTROL],
  ])("refuses %j", (value, reason) => {
    expect(relativePathError(value)).toBe(reason);
  });
});

describe("Build Filter patterns", () => {
  it.each([
    "",
    "   ",
    "src/**",
    " src/** ",
    "src/**/*.{js,ts}",
    "docs/[a-c]*.md",
    "**/*.go",
    // The doublestar compile stays server-side: only the certain case is marked.
    "a{b",
  ])("accepts %j", (value) => {
    expect(buildFilterPatternError(value)).toBeNull();
  });

  it.each([
    ["/abs/**", ABSOLUTE],
    ["../x", DOTDOT],
    ["src/../x", DOTDOT],
    ["src\\app", BACKSLASH],
    ["a".repeat(513), TOO_LONG],
    ["a\tb", CONTROL],
    ["[", "services.buildFilterUnclosedClass"],
    ["src/[abc", "services.buildFilterUnclosedClass"],
  ])("refuses %j", (value, reason) => {
    expect(buildFilterPatternError(value)).toBe(reason);
  });
});

// The verdicts are pinned against bex-api in
// lego/backend/testdata/validation/health-check-path.json; these pin the reason
// each refusal shows (w3-routine/302).
describe("Health Check Path", () => {
  const SLASH = "services.healthCheckPathSlash";
  const DOUBLE_SLASH = "services.healthCheckPathDoubleSlash";
  const SPACE = "services.healthCheckPathSpace";
  const FRAGMENT = "services.healthCheckPathFragment";
  const ESCAPE = "services.healthCheckPathEscape";

  it.each([
    "",
    "   ",
    "/",
    "/healthz",
    "  /healthz  ",
    "/healthz?ready=1",
    "/health%20check?msg=ok%21",
    "/a//b",
  ])("accepts %j", (value) => {
    expect(healthCheckPathError(value)).toBeNull();
  });

  it.each([
    ["healthz", SLASH],
    ["  healthz", SLASH],
    ["h/z", SLASH],
    ["//host/x", DOUBLE_SLASH],
    ["/a b", SPACE],
    ["/healthz?q=a b", SPACE],
    ["/a\u3000b", SPACE],
    ["/a\tb", CONTROL],
    ["/a\u0000", CONTROL],
    ["/a\u007f", CONTROL],
    ["/healthz#ready", FRAGMENT],
    ["/a%2", ESCAPE],
    ["/healthz?q=%zz", ESCAPE],
  ])("refuses %j", (value, reason) => {
    expect(healthCheckPathError(value)).toBe(reason);
  });

  it("refuses a path over 2048 bytes, and accepts one of exactly that", () => {
    const tooLong = "services.staticRulePathTooLong";
    expect(healthCheckPathError("/" + "a".repeat(2047))).toBeNull();
    expect(healthCheckPathError("/" + "a".repeat(2048))).toBe(tooLong);
    // 684 characters, 2050 bytes.
    expect(healthCheckPathError("/" + "中".repeat(683))).toBe(tooLong);
  });
});

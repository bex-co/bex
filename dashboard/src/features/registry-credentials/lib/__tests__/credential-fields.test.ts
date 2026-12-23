import { describe, expect, it } from "vitest";
import {
  authTokenError,
  canonicalRegistryHost,
  usernameError,
} from "../credential-fields";

// w21/053: these mirror bex-api's rules
// (lego/backend/internal/registrycreds TestCredentialFieldVectors, which pins
// the same username and token vectors).
describe("canonicalRegistryHost", () => {
  it.each([
    ["ghcr.io", "ghcr.io"],
    ["registry.example.com:5000", "registry.example.com:5000"],
    ["localhost:5000", "localhost:5000"],
    ["localhost", "localhost"],
    // What the server drops or folds: the scheme, trailing slashes, case.
    ["https://GHCR.IO/", "ghcr.io"],
    ["HTTP://ghcr.io///", "ghcr.io"],
    ["ghcr.io/", "ghcr.io"],
    ["  ghcr.io  ", "ghcr.io"],
    ["docker.io", "docker.io"],
    ["index.docker.io", "docker.io"],
    ["registry-1.docker.io", "docker.io"],
    ["Registry.Hub.Docker.Com", "docker.io"],
    ["a-b.c-d.example.org:65535", "a-b.c-d.example.org:65535"],
  ])("reads %j as %j", (raw, canonical) => {
    expect(canonicalRegistryHost(raw)).toBe(canonical);
  });
});

describe("usernameError", () => {
  it.each(["alice", "alice@example.com", "中文用户", "a b", ""])(
    "accepts %j",
    (raw) => {
      expect(usernameError(raw)).toBeNull();
    },
  );

  it.each(["qa\tuser", "a\nb", "a\u0000b", "a\u007fb", "a\u0085b"])(
    "refuses a control character in %j",
    (raw) => {
      expect(usernameError(raw)).toBe("registryCredentials.usernameControl");
    },
  );

  it("drops surrounding whitespace, as the dialog sends it", () => {
    expect(usernameError("  alice\t")).toBeNull();
  });

  it("counts bytes, not characters", () => {
    expect(usernameError("u".repeat(253))).toBeNull();
    expect(usernameError("u".repeat(254))).toBe(
      "registryCredentials.usernameTooLong",
    );
    // 85 Chinese characters are 255 bytes.
    expect(usernameError("中".repeat(84))).toBeNull();
    expect(usernameError("中".repeat(85))).toBe(
      "registryCredentials.usernameTooLong",
    );
  });
});

describe("authTokenError", () => {
  it("allows up to 64 KiB", () => {
    expect(authTokenError("t".repeat(64 * 1024))).toBeNull();
    expect(authTokenError("t".repeat(64 * 1024 + 1))).toBe(
      "registryCredentials.authTokenTooLong",
    );
    expect(authTokenError("")).toBeNull();
  });
});

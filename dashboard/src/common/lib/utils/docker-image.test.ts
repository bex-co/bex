import { describe, expect, it } from "vitest";
import {
  dockerImageProblem,
  isImageDigest,
  isValidDockerImageRef,
  parseDockerImageRef,
} from "./docker-image";

// w4/406: the dashboard mirrors bex-api's ValidateImage row-local rules.
describe("dockerImageProblem", () => {
  // The field validates on every keystroke. A name that fails to match once its
  // run of letters is long must be refused at once, not after the regex has
  // tried every way to split the run (2^n steps: 30 characters took half a
  // minute).
  it.each([
    "a".repeat(40) + "!",
    `ghcr.io/${"a".repeat(40)}A`,
    `${"ab".repeat(30)}@`,
  ])("refuses a long near-miss name without backtracking", (ref) => {
    const start = performance.now();
    expect(dockerImageProblem(ref)).toBe("malformed");
    expect(performance.now() - start).toBeLessThan(100);
  });

  it.each([
    "not a valid ref!!",
    "Nginx:latest",
    "ghcr.io/Traefik/whoami:v1.10",
    "nginx@sha256:abc",
    "nginx:",
    "/nginx",
    "nginx//x",
  ])("marks %s malformed", (ref) => {
    expect(dockerImageProblem(ref)).toBe("malformed");
    expect(isValidDockerImageRef(ref)).toBe(false);
  });

  it.each([
    "localhost:5000/x:1",
    "localhost/x:1",
    "169.254.169.254/x:1",
    "10.0.0.5/x:1",
    "192.168.1.20:5000/x:1",
    "127.0.0.1/x:1",
    "[::1]:5000/x:1",
    "[fe80::1]/x:1",
  ])("marks %s as a private host", (ref) => {
    expect(dockerImageProblem(ref)).toBe("privateHost");
  });

  it.each([
    "ghcr.io/traefik/whoami:v1.10",
    "nginx",
    "nginx:latest",
    "docker.io/library/nginx:1.27",
    "myregistry.example.com:5000/team/app:v2",
    // A DNS name that starts with an IPv6 prefix's letters is still a
    // public registry, not a private host.
    "ff.example.com/team/app:v1",
    "fc.example.com/team/app:v1",
    "fd-registry.example.com/app:v1",
    "fe8a.example.com/app:v1",
    `nginx@sha256:${"a".repeat(64)}`,
    `nginx:1.27@sha256:${"a".repeat(64)}`,
    `myregistry.example.com:5000/team/app:v2@sha256:${"a".repeat(64)}`,
    "8.8.8.8/x:1",
  ])("accepts %s", (ref) => {
    expect(dockerImageProblem(ref)).toBeNull();
    expect(isValidDockerImageRef(ref)).toBe(true);
  });

  it("marks an over-long reference", () => {
    expect(dockerImageProblem(`ghcr.io/${"a".repeat(520)}/x:1`)).toBe(
      "tooLong",
    );
  });

  it("leaves emptiness to the required check", () => {
    expect(dockerImageProblem("")).toBeNull();
    expect(dockerImageProblem("   ")).toBeNull();
    expect(isValidDockerImageRef("")).toBe(false);
  });
});

// w1/166: the deploy header links an image from these parts.
describe("parseDockerImageRef", () => {
  const sha = `sha256:${"a".repeat(64)}`;

  it.each([
    ["nginx", "docker.io", ["nginx"], null, null],
    ["acme/web:1", "docker.io", ["acme", "web"], "1", null],
    [
      "docker.io/library/nginx:1.27",
      "docker.io",
      ["library", "nginx"],
      "1.27",
      null,
    ],
    [
      "ghcr.io/acme/team/web@" + sha,
      "ghcr.io",
      ["acme", "team", "web"],
      null,
      sha,
    ],
    [
      "Registry.Example.com:5000/web:v2@" + sha,
      "registry.example.com:5000",
      ["web"],
      "v2",
      sha,
    ],
    ["localhost/web", "localhost", ["web"], null, null],
    ["[::1]:5000/web:1", "[::1]:5000", ["web"], "1", null],
    ["  quay.io/acme/web:1  ", "quay.io", ["acme", "web"], "1", null],
  ])("splits %s", (image, host, path, tag, digest) => {
    expect(parseDockerImageRef(image)).toEqual({ host, path, tag, digest });
  });

  it.each([
    "",
    "javascript:alert(1)",
    "https://ghcr.io/acme/web",
    "ghcr.io/../web",
    "ghcr.io/acme/web:1/x",
    "ghcr.io/acme/web x",
    "nginx@sha256:abc",
  ])("refuses %j", (image) => {
    expect(parseDockerImageRef(image)).toBeNull();
  });
});

describe("isImageDigest", () => {
  it("takes a digest of a registered algorithm at its length", () => {
    expect(isImageDigest(`sha256:${"0".repeat(64)}`)).toBe(true);
    expect(isImageDigest(`sha512:${"0".repeat(128)}`)).toBe(true);
  });

  it.each([
    "",
    "sha256:abc",
    `sha256:${"0".repeat(63)}/..`,
    `md5:${"0".repeat(32)}`,
  ])("refuses %j", (value) => {
    expect(isImageDigest(value)).toBe(false);
  });
});

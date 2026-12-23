import { describe, expect, it } from "vitest";
import {
  credentialFitsImage,
  registryForImage,
  registryHostOrLabel,
  canReplace,
} from "@/features/registry-credentials/lib/registries";

// Render's image parser (its `parsedRegistryType`), which narrows the
// Credential dropdown of Render's service image forms (w4/735). Every
// expectation is what Render's own parser, run from its dashboard bundle's
// RegistryIcon chunk on 2026-11-27, answered for the same input.
describe("registryForImage", () => {
  it.each([
    ["ghcr.io/acme/web:1", "GITHUB"],
    ["GHCR.io/acme/web", "GITHUB"],
    ["nginx", "DOCKER"],
    ["nginx:1.27", "DOCKER"],
    ["acme/web:1", "DOCKER"],
    ["acme/team/web", null],
    ["library/nginx", "DOCKER"],
    ["docker.io/library/nginx", "DOCKER"],
    ["docker.io/nginx", "DOCKER"],
    ["index.docker.io/acme/web", "DOCKER"],
    ["registry-1.docker.io/acme/web", "DOCKER"],
    ["registry.gitlab.com/acme/web", "GITLAB"],
    ["gitlab.example.com/acme/web", "GITLAB"],
    ["us-docker.pkg.dev/proj/repo/web", "GOOGLE_ARTIFACT"],
    ["gcr.io/proj/web", null],
    ["k8s.gcr.io/pause", null],
    ["registry.k8s.io/pause", null],
    ["registry.k8s.io", null],
    ["123456789012.dkr.ecr.us-east-1.amazonaws.com/web", "AWS_ECR"],
    ["123456789012.dkr.ecr.us-east-1.amazonaws.com", "DOCKER"],
    ["registry.example.com/web:1", null],
    ["registry.example.com:5000/web", null],
    ["localhost/web", "DOCKER"],
    ["localhost:5000/web", "DOCKER"],
    ["ghcr.io", "GITHUB"],
    ["ghcr.io/", "GITHUB"],
    ["ghcr.io/acme", "GITHUB"],
    ["docker.io", "DOCKER"],
    ["registry.gitlab.com", "GITLAB"],
    ["acme/web/", "DOCKER"],
    ["acme/web:", "DOCKER"],
    ["registry.example.com/", "DOCKER"],
    ["quay.io/acme/web", null],
    ["ghcr.io/acme/web/sub:1", "GITHUB"],
    ["mcr.microsoft.com/dotnet/runtime:8.0", null],
    ["public.ecr.aws/nginx/nginx", null],
  ])("%j is %j on Render", (image, registry) => {
    expect(registryForImage(image)).toBe(registry);
  });

  it("names no registry for a blank field", () => {
    expect(registryForImage("")).toBeNull();
    expect(registryForImage("   ")).toBeNull();
  });
});

describe("credentialFitsImage", () => {
  const github = { registry: "GITHUB" as const, host: "ghcr.io" };
  const hub = { registry: "DOCKER" as const, host: "docker.io" };
  const gitlab = { registry: "GITLAB" as const, host: "registry.gitlab.com" };
  const own = { registry: null, host: "https://GitLab.example.com/" };

  it("keeps the credentials for the image's registry", () => {
    expect(credentialFitsImage(github, "ghcr.io/acme/web:1")).toBe(true);
    expect(credentialFitsImage(hub, "ghcr.io/acme/web:1")).toBe(false);
    expect(credentialFitsImage(own, "ghcr.io/acme/web:1")).toBe(false);
    expect(credentialFitsImage(hub, "nginx:1.27")).toBe(true);
    expect(credentialFitsImage(github, "nginx:1.27")).toBe(false);
  });

  it("keeps a credential without a host for every host of its registry", () => {
    const ecr = { registry: "AWS_ECR" as const, host: "" };
    const google = { registry: "GOOGLE_ARTIFACT" as const, host: "" };
    for (const [own, other, image] of [
      [ecr, google, "123456789012.dkr.ecr.us-east-1.amazonaws.com/web"],
      [ecr, google, "210987654321.dkr.ecr.eu-west-1.amazonaws.com/web"],
      [google, ecr, "us-docker.pkg.dev/proj/repo/web"],
    ] as const) {
      expect(credentialFitsImage(own, image)).toBe(true);
      expect(credentialFitsImage(other, image)).toBe(false);
    }
  });

  it("keeps a self-hosted credential for its own host only", () => {
    // Render's parser calls any host with "gitlab" in it GitLab.
    expect(credentialFitsImage(own, "gitlab.example.com/acme/web")).toBe(true);
    expect(credentialFitsImage(gitlab, "gitlab.example.com/acme/web")).toBe(
      true,
    );
    expect(credentialFitsImage(own, "registry.gitlab.com/acme/web")).toBe(
      false,
    );
  });

  it("keeps every credential for a host Render has no registry for", () => {
    for (const credential of [github, hub, gitlab, own]) {
      expect(
        credentialFitsImage(credential, "registry.example.com/web:1"),
      ).toBe(true);
      expect(credentialFitsImage(credential, "")).toBe(true);
    }
  });
});

// bex-api's checkReplaces (lego/backend/internal/registrycreds/registry.go,
// TestReplacementServesWhatTheOldCredentialDid).
describe("canReplace", () => {
  const ecr = { registry: "AWS_ECR" as const, host: "" };
  const east = {
    registry: "AWS_ECR" as const,
    host: "123456789012.dkr.ecr.us-east-1.amazonaws.com",
  };
  const west = {
    registry: "AWS_ECR" as const,
    host: "123456789012.dkr.ecr.eu-west-1.amazonaws.com",
  };
  const google = { registry: "GOOGLE_ARTIFACT" as const, host: "" };
  const own = { registry: null, host: "https://GitLab.example.com/" };

  it.each([
    ["two with no host", ecr, ecr, true],
    ["one with a host", ecr, east, true],
    ["the same host", east, east, true],
    ["two hosts", east, west, false],
    ["two registries with no host", ecr, google, false],
    [
      "a self-hosted one's own host",
      own,
      { registry: null, host: "gitlab.example.com" },
      true,
    ],
    [
      "two self-hosted hosts",
      own,
      { registry: null, host: "registry.example.com" },
      false,
    ],
    ["a self-hosted one and a registry", own, ecr, false],
  ])("%s", (_, a, b, same) => {
    expect(canReplace(a, b)).toBe(same);
    expect(canReplace(b, a)).toBe(same);
  });
});

describe("registryHostOrLabel", () => {
  it.each([
    ["ghcr.io", { registry: "GITHUB" as const, host: "ghcr.io" }],
    ["AWS ECR", { registry: "AWS_ECR" as const, host: "" }],
    ["registry.example.com", { registry: null, host: "registry.example.com" }],
  ])("is %j", (text, credential) => {
    expect(registryHostOrLabel(credential)).toBe(text);
  });
});

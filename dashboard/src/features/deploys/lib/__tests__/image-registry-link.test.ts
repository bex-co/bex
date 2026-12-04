import { describe, expect, it } from "vitest";
import { imageRegistryLink } from "../image-registry-link";

// Render's registry links (the `RegistryIcon` chunk of its dashboard bundle,
// docs/render-artifacts/deploy-detail-page.md § Registry link, w1/166).
const SHA = `sha256:${"4f1e2a9b".repeat(8)}`;
const OTHER_SHA = `sha256:${"0a1b2c3d".repeat(8)}`;

// Every site a link may lead to: the registries' own.
const REGISTRY_SITES = [
  /^hub\.docker\.com$/,
  /^ghcr\.io$/,
  /^console\.cloud\.google\.com$/,
  /^[a-z0-9-]+\.console\.aws\.amazon\.com$/,
  /^mcr\.microsoft\.com$/,
  /^gallery\.ecr\.aws$/,
  /^quay\.io$/,
];

describe("imageRegistryLink", () => {
  it.each([
    // Docker Hub: the tag's page, an official image under library/.
    [
      "nginx:1.27",
      "",
      "DOCKER",
      "https://hub.docker.com/layers/library/nginx/1.27",
    ],
    [
      "nginx",
      "",
      "DOCKER",
      "https://hub.docker.com/layers/library/nginx/latest",
    ],
    [
      "docker.io/library/nginx:1.27",
      "",
      "DOCKER",
      "https://hub.docker.com/layers/library/nginx/1.27",
    ],
    [
      "index.docker.io/nginx:1.27",
      "",
      "DOCKER",
      "https://hub.docker.com/layers/library/nginx/1.27",
    ],
    [
      "docker.io/ealen/echo-server:0.9.2",
      SHA,
      "DOCKER",
      "https://hub.docker.com/layers/ealen/echo-server/0.9.2",
    ],
    [
      "ealen/echo-server:0.9.2",
      "",
      "DOCKER",
      "https://hub.docker.com/layers/ealen/echo-server/0.9.2",
    ],
    // A digest alone has no tag: the repository's tags.
    [
      `nginx@${SHA}`,
      "",
      "DOCKER",
      "https://hub.docker.com/r/library/nginx/tags",
    ],
    [
      `nginx:1.27@${SHA}`,
      "",
      "DOCKER",
      "https://hub.docker.com/layers/library/nginx/1.27",
    ],
    // GitHub's registry: the package.
    ["ghcr.io/acme/web:v1", "", "GITHUB", "https://ghcr.io/acme/web"],
    [
      `ghcr.io/acme/team/web@${SHA}`,
      "",
      "GITHUB",
      "https://ghcr.io/acme/team/web",
    ],
    // Google Artifact Registry and ECR: the digest's page in the console.
    [
      "us-docker.pkg.dev/acme-prod/images/web:1",
      SHA,
      "GOOGLE_ARTIFACT",
      `https://console.cloud.google.com/artifacts/docker/acme-prod/us/images/web/${SHA}?project=acme-prod`,
    ],
    [
      `europe-west1-docker.pkg.dev/acme-prod/images/team/web@${SHA}`,
      "",
      "GOOGLE_ARTIFACT",
      `https://console.cloud.google.com/artifacts/docker/acme-prod/europe-west1/images/team%2Fweb/${SHA}?project=acme-prod`,
    ],
    [
      "123456789012.dkr.ecr.us-east-1.amazonaws.com/web:1",
      SHA,
      "AWS_ECR",
      `https://us-east-1.console.aws.amazon.com/ecr/repositories/private/123456789012/web/_/image/${SHA}/details?region=us-east-1`,
    ],
    [
      "123456789012.dkr.ecr-fips.us-gov-west-1.amazonaws.com/team/web:1",
      SHA,
      "AWS_ECR",
      `https://us-gov-west-1.console.aws.amazon.com/ecr/repositories/private/123456789012/team/web/_/image/${SHA}/details?region=us-gov-west-1`,
    ],
    // The four hosts Render names beside its credential registries.
    [
      "mcr.microsoft.com/dotnet/aspnet:8.0",
      "",
      "MCR",
      "https://mcr.microsoft.com/artifact/mar/dotnet/aspnet/tag/8.0",
    ],
    [
      `mcr.microsoft.com/dotnet/aspnet@${SHA}`,
      "",
      "MCR",
      "https://mcr.microsoft.com/artifact/mar/dotnet/aspnet",
    ],
    [
      "public.ecr.aws/nginx/nginx:1.27",
      "",
      "ECR_PUBLIC",
      "https://gallery.ecr.aws/nginx/nginx",
    ],
    [
      "quay.io/prometheus/node-exporter:v1.8.2",
      "",
      "QUAY",
      "https://quay.io/repository/prometheus/node-exporter?tab=tags",
    ],
    [
      "quay.io/prometheus/node-exporter:v1.8.2",
      SHA,
      "QUAY",
      `https://quay.io/repository/prometheus/node-exporter/manifest/${SHA}`,
    ],
    [
      "dhi.io/python:3.13",
      "",
      "DHI",
      "https://hub.docker.com/hardened-images/catalog/dhi/python/images",
    ],
  ])("links %s (sha %j) to %s's page", (image, sha, registry, url) => {
    const link = imageRegistryLink(image, sha);
    expect(link).toEqual({ registry, url });
    const parsed = new URL(url);
    expect(parsed.protocol).toBe("https:");
    expect(REGISTRY_SITES.some((site) => site.test(parsed.hostname))).toBe(
      true,
    );
    // Nothing in it that a URL parser would rewrite.
    expect(parsed.href).toBe(url);
  });

  it("prefers the deploy's digest over the reference's own", () => {
    expect(imageRegistryLink(`quay.io/acme/web@${OTHER_SHA}`, SHA)?.url).toBe(
      `https://quay.io/repository/acme/web/manifest/${SHA}`,
    );
  });

  it.each([
    // Hosts Render links nowhere.
    ["registry.example.com/web:1", SHA],
    ["registry.example.com:5000/team/web:1", ""],
    ["localhost:5000/web:1", ""],
    ["gcr.io/acme/web:1", SHA],
    ["zot.bex-registry.svc:5000/ws/web:abc", ""],
    // GitLab's registry has no page Render links.
    ["registry.gitlab.com/acme/web:1", SHA],
    // Google Artifact Registry and ECR before the digest is known, or on a
    // host or path their consoles do not take.
    ["us-docker.pkg.dev/acme-prod/images/web:1", ""],
    ["us-docker.pkg.dev/acme-prod/web:1", SHA],
    ["gcr.pkg.dev/acme-prod/images/web:1", SHA],
    ["123456789012.dkr.ecr.us-east-1.amazonaws.com/web:1", ""],
    ["123456789012.dkr.ecr.us-east-1.amazonaws.com.evil.example/web:1", SHA],
    // Docker Hub has no deeper names.
    ["docker.io/acme/team/web:1", ""],
  ])("leaves %s (sha %j) unlinked", (image, sha) => {
    expect(imageRegistryLink(image, sha)).toBeNull();
  });

  // The URL is built from the parsed reference, never from the text: an odd
  // string never parses, so it can lead to no scheme or site of its own.
  it.each([
    "javascript:alert(1)",
    "JavaScript:alert(document.cookie)//ghcr.io/acme/web",
    "data:text/html,<script>alert(1)</script>",
    "https://evil.example/acme/web",
    "//evil.example/acme/web",
    "ghcr.io@evil.example/acme/web",
    "ghcr.io/../../evil.example/web",
    "ghcr.io/acme/%2e%2e/web",
    "ghcr.io/acme/web:v1/../../../evil",
    "ghcr.io/acme/web?next=https://evil.example",
    "ghcr.io/acme/web#@evil.example",
    'ghcr.io/acme/web:1"><img src=x onerror=alert(1)>',
    "ghcr.io/acme/web x",
    "ghcr.io/acme/web\nhttps://evil.example",
    "ghcr.io/acme\\web",
    "nginx:1.27 javascript:alert(1)",
  ])("makes no link of %j", (image) => {
    expect(imageRegistryLink(image, SHA)).toBeNull();
  });

  it("ignores a digest that is not one", () => {
    expect(
      imageRegistryLink("quay.io/acme/web:1", "sha256:x/../../evil.example")
        ?.url,
    ).toBe("https://quay.io/repository/acme/web?tab=tags");
    expect(
      imageRegistryLink(
        "123456789012.dkr.ecr.us-east-1.amazonaws.com/web:1",
        "https://evil.example",
      ),
    ).toBeNull();
  });
});

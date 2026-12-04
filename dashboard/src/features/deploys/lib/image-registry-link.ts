import {
  isImageDigest,
  parseDockerImageRef,
} from "@/common/lib/utils/docker-image";
import { canonicalRegistryHost } from "@/features/registry-credentials/lib/credential-fields";
import {
  renderRegistryForSegment,
  type RenderRegistry,
} from "@/features/registry-credentials/lib/registries";

/**
 * The registries Render links an image to (its dashboard's `RegistryIcon`
 * chunk, w1/166): the five of its credential enum, and four hosts it names
 * only there.
 */
export type ImageRegistry =
  RenderRegistry | "MCR" | "ECR_PUBLIC" | "QUAY" | "DHI";

const MORE_REGISTRIES = new Map<string, ImageRegistry>([
  ["mcr.microsoft.com", "MCR"],
  ["public.ecr.aws", "ECR_PUBLIC"],
  ["quay.io", "QUAY"],
  ["dhi.io", "DHI"],
]);

const GOOGLE_ARTIFACT_HOST = /^([a-z0-9-]+)-docker\.pkg\.dev$/;
const ECR_HOST = /^(\d+)\.dkr\.ecr(?:-fips)?\.([a-z0-9-]+)\.amazonaws\.com$/;

export interface ImageRegistryLink {
  registry: ImageRegistry;
  url: string;
}

/**
 * The image's page on its registry, as Render's deploy header links it, or
 * null where Render links nowhere: a host it maps to no registry, GitLab's
 * registry, and Google Artifact Registry or ECR while the deploy's digest is
 * unknown. `imageSha` is the digest the deploy ran, which a reference that
 * names none needs for those two and Quay's manifest page.
 *
 * Each part of the URL is a part of the parsed reference, which Docker's
 * grammar holds to letters, digits and `._-:+`, set into a fixed https
 * address on the registry's own site: an odd image string parses to nothing
 * and stays plain text, so it can never make a link to another site.
 */
export function imageRegistryLink(
  image: string,
  imageSha: string,
): ImageRegistryLink | null {
  const ref = parseDockerImageRef(image);
  if (!ref) return null;
  const host = canonicalRegistryHost(ref.host);
  const registry =
    renderRegistryForSegment(host) ?? MORE_REGISTRIES.get(host) ?? null;
  if (!registry) return null;
  // Docker's default tag; Render reads a bare name as `latest` too.
  const tag = ref.tag ?? (ref.digest ? null : "latest");
  const digest = isImageDigest(imageSha) ? imageSha : ref.digest;
  const url = registryUrl(registry, host, ref.path, tag, digest);
  return url ? { registry, url } : null;
}

function registryUrl(
  registry: ImageRegistry,
  host: string,
  path: string[],
  tag: string | null,
  digest: string | null,
): string | null {
  const repository = path.join("/");
  switch (registry) {
    case "DOCKER": {
      // Docker Hub names are `namespace/name`, official images `library/`.
      if (path.length > 2) return null;
      const [namespace, name] = path.length === 1 ? ["library", ...path] : path;
      // A digest alone has no tag page; Render's would put the digest there.
      return tag
        ? `https://hub.docker.com/layers/${namespace}/${name}/${tag}`
        : `https://hub.docker.com/r/${namespace}/${name}/tags`;
    }
    case "GITHUB":
      return `https://ghcr.io/${repository}`;
    case "GITLAB":
      return null;
    case "GOOGLE_ARTIFACT":
      return digest && googleArtifactUrl(host, path, digest);
    case "AWS_ECR":
      return digest && ecrUrl(host, repository, digest);
    case "MCR":
      return `https://mcr.microsoft.com/artifact/mar/${repository}${tag ? `/tag/${tag}` : ""}`;
    case "ECR_PUBLIC":
      return `https://gallery.ecr.aws/${repository}`;
    case "QUAY":
      return `https://quay.io/repository/${repository}${digest ? `/manifest/${digest}` : "?tab=tags"}`;
    case "DHI":
      return `https://hub.docker.com/hardened-images/catalog/dhi/${repository}/images`;
  }
}

/** `<location>-docker.pkg.dev/<project>/<repository>/<image…>` in Google's console. */
function googleArtifactUrl(
  host: string,
  path: string[],
  digest: string,
): string | null {
  const location = GOOGLE_ARTIFACT_HOST.exec(host)?.[1];
  const [project, repository, ...image] = path;
  if (!location || image.length === 0 || project.includes(".")) return null;
  return `https://console.cloud.google.com/artifacts/docker/${project}/${location}/${repository}/${encodeURIComponent(image.join("/"))}/${digest}?project=${project}`;
}

/** `<account>.dkr.ecr.<region>.amazonaws.com/<repository>` in AWS's console. */
function ecrUrl(
  host: string,
  repository: string,
  digest: string,
): string | null {
  const match = ECR_HOST.exec(host);
  if (!match) return null;
  const [, account, region] = match;
  return `https://${region}.console.aws.amazon.com/ecr/repositories/private/${account}/${repository}/_/image/${digest}/details?region=${region}`;
}

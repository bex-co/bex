import { canonicalRegistryHost } from "@/features/registry-credentials/lib/credential-fields";

/**
 * Render's registry enum, in the order its Add Credential dialog lists it
 * (docs/render-artifacts/registry-credential-dialog.md, w4/m670).
 */
export const RENDER_REGISTRIES = [
  "GITHUB",
  "GITLAB",
  "DOCKER",
  "GOOGLE_ARTIFACT",
  "AWS_ECR",
] as const;

export type RenderRegistry = (typeof RENDER_REGISTRIES)[number];

/** Render's labels for its registries: product names, the same in every language. */
export const REGISTRY_LABELS: Record<RenderRegistry, string> = {
  GITHUB: "GitHub",
  GITLAB: "GitLab",
  DOCKER: "Docker",
  GOOGLE_ARTIFACT: "Google Artifact",
  AWS_ECR: "AWS ECR",
};

/** Where a credential signs in: one host, or with host "" every host of its
 *  registry (w27/m1136); a null registry is a self-hosted one. */
export interface CredentialRegistry {
  registry: RenderRegistry | null;
  host: string;
}

/** A credential's registry as the list names it (w1/222): Render's label, or
 *  the host of a self-hosted registry Render has no value for. */
export function registryLabel(entry: CredentialRegistry): string {
  return entry.registry ? REGISTRY_LABELS[entry.registry] : entry.host;
}

/** What a credential signs in to, for a name or a sentence: its host, or its
 *  registry when it names no host. */
export function registryHostOrLabel(entry: CredentialRegistry): string {
  return entry.host || registryLabel(entry);
}

export function isRenderRegistry(value: unknown): value is RenderRegistry {
  return RENDER_REGISTRIES.includes(value as RenderRegistry);
}

// Render's image parser, from the RegistryIcon chunk of its dashboard bundle
// (docs/render-artifacts/registry-credential-dialog.md, read 2026-11-27).
const RENDER_FIXED_HOSTS = new Set([
  "docker.io",
  "ghcr.io",
  "registry.gitlab.com",
]);
const RENDER_KNOWN_HOSTS = new Set([
  ...RENDER_FIXED_HOSTS,
  "registry.k8s.io",
  "k8s.gcr.io",
]);

/** The registry Render's parser gives an image's first path segment. */
export function renderRegistryForSegment(
  segment: string,
): RenderRegistry | null {
  const host = segment.toLowerCase();
  if (/pkg\.dev/.test(host)) return "GOOGLE_ARTIFACT";
  if (/dkr\.ecr/.test(host)) return "AWS_ECR";
  if (host === "docker.io" || host.endsWith(".docker.io")) return "DOCKER";
  if (host === "ghcr.io") return "GITHUB";
  return /gitlab/.test(host) ? "GITLAB" : null;
}

/**
 * The registry Render's image parser gives an image (its
 * `parsedRegistryType`), which narrows the Credential dropdown of Render's
 * service image forms (w4/735), or null to list every credential: a blank
 * field, or a host Render has no registry for. A name with no host, such as
 * `nginx` or `acme/web`, is Docker Hub.
 */
export function registryForImage(raw: string): RenderRegistry | null {
  const image = raw.trim();
  if (image === "") return null;
  const [first, , third] = image.split("/");
  const registry = renderRegistryForSegment(first);
  if (!image.includes("/")) {
    return RENDER_KNOWN_HOSTS.has(image) ? registry : "DOCKER";
  }
  const known = RENDER_KNOWN_HOSTS.has(first);
  if (!known && /[:/]$/.test(image)) return "DOCKER";
  if (
    !RENDER_FIXED_HOSTS.has(first) &&
    first !== "library" &&
    registry !== "AWS_ECR"
  ) {
    return !known && /^[^/.]*\/[^/]*$/.test(image) ? "DOCKER" : registry;
  }
  if (known && third === undefined) return registry;
  return registry ?? "DOCKER";
}

/**
 * The host bex-api checks a chosen credential against (`registryHost`,
 * lego/backend/internal/registrycreds/pullsecret.go): the first path segment
 * when it names a host (a dot, a port, or localhost), Docker Hub otherwise.
 */
function imageRegistryHost(image: string): string {
  const [first, ...path] = image.trim().split("/");
  const named =
    path.length > 0 && (first === "localhost" || /[.:]/.test(first));
  return named ? canonicalRegistryHost(first) : "docker.io";
}

/**
 * Whether Render's service image forms list a credential for an image
 * (w4/735): every credential while the image names no registry Render
 * knows, otherwise the credentials for that registry. A self-hosted
 * credential, which Render's enum cannot name, matches only its own host.
 */
export function credentialFitsImage(
  credential: CredentialRegistry,
  image: string,
): boolean {
  const registry = registryForImage(image);
  if (registry === null) return true;
  return credential.registry === null
    ? canonicalRegistryHost(credential.host) === imageRegistryHost(image)
    : credential.registry === registry;
}

/**
 * Whether bex-api lets one credential replace another (`checkReplaces`,
 * lego/backend/internal/registrycreds/registry.go): the same registry, and the
 * same host when both name one.
 */
export function canReplace(
  a: CredentialRegistry,
  b: CredentialRegistry,
): boolean {
  return (
    a.registry === b.registry &&
    (!a.host ||
      !b.host ||
      canonicalRegistryHost(a.host) === canonicalRegistryHost(b.host))
  );
}

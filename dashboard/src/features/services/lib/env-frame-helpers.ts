export const ENV_LIST_PAGE_SIZE = 100;

export type RawEnvVar = {
  id: string | null;
  key: string | null;
  // Optional on the type, not just nullable: a response cached before w4/m120
  // has no such field at all, and "absent" is a different state from "empty"
  // (see EnvVarKey.managedBy).
  managedBy?: string | null;
};

export type RawEnvVarPageItem = {
  envVar: RawEnvVar | null;
  cursor: string | null;
} | null;

export function mapEnvVarPage(
  raw: Array<RawEnvVarPageItem> | null | undefined,
) {
  const items = (raw ?? []).filter(
    (item): item is NonNullable<RawEnvVarPageItem> =>
      Boolean(item?.envVar?.key),
  );
  const keys = items
    .map((item) => item.envVar)
    .filter(
      (envVar): envVar is RawEnvVar & { key: string } => envVar?.key != null,
    )
    .map((envVar) => ({
      id: envVar.id ?? envVar.key,
      key: envVar.key,
      ...("managedBy" in envVar ? { managedBy: envVar.managedBy } : {}),
    }));
  return { items, keys };
}

/**
 * The keys' first page, the read the Environment page makes: its loading frame
 * looks for the same read in Apollo's cache (w1/211).
 */
export function envVarKeysFirstPage(serviceId: string) {
  return { serviceId, limit: ENV_LIST_PAGE_SIZE };
}

/** How many keys a page of the list holds, as useEnvVarKeys counts them. */
export function envVarKeyCount(
  raw: Array<RawEnvVarPageItem> | null | undefined,
) {
  return mapEnvVarPage(raw).keys.length;
}

export type RawSecretFilePageItem = {
  secretFile: { id: string | null; name: string | null } | null;
  cursor: string | null;
} | null;

export function mapSecretFilePage(
  raw: Array<RawSecretFilePageItem> | null | undefined,
) {
  const items = (raw ?? []).filter(
    (item): item is NonNullable<RawSecretFilePageItem> =>
      Boolean(item?.secretFile?.name),
  );
  const names = items
    .map((item) => item.secretFile)
    .filter(
      (file): file is { id: string | null; name: string } => file?.name != null,
    )
    .map((file) => ({ id: file.id ?? file.name, name: file.name }));
  return { items, names };
}

/**
 * The names' first page, the read the Environment page makes: its loading
 * frame looks for the same read in Apollo's cache (w1/211).
 */
export function secretFileNamesFirstPage(serviceId: string) {
  return { serviceId, limit: ENV_LIST_PAGE_SIZE };
}

/** How many names a page of the list holds, as useSecretFileNames counts them. */
export function secretFileNameCount(
  raw: Array<RawSecretFilePageItem> | null | undefined,
) {
  return mapSecretFilePage(raw).names.length;
}

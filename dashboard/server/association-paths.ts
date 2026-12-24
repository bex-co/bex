/** The two app-association documents, served as public JSON. */
export const ASSOCIATION_PATHS = [
  "/.well-known/apple-app-site-association",
  "/.well-known/assetlinks.json",
] as const;

/** True for an association document's decoded path. The static handler and the
 * route rules also match it with a trailing slash. */
export function isAssociationPath(pathname: string): boolean {
  const path = pathname.replace(/\/+$/, "");
  return ASSOCIATION_PATHS.some((document) => document === path);
}

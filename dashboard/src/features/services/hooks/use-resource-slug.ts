import { useEffect, useMemo, useState } from "react";
import {
  resourceSlug,
  shortResourceSlug,
} from "@/common/lib/utils/resource-slug";

/**
 * The resource name bex-api will derive from `name` (w5/m153), or `null` for
 * an empty name and while a name's sha256 is still computing. Most names
 * resolve in the same render; only a slug over 30 characters, or none, waits on
 * Web Crypto. A create gives it a suffix when another service keeps it.
 */
export function useResourceSlug(name: string): string | null {
  // The form renders on every keystroke in any field, and a name has no limit.
  const short = useMemo(
    () => (name === "" ? null : shortResourceSlug(name)),
    [name],
  );
  const needsHash = name !== "" && short === null;
  const [hashed, setHashed] = useState<{ name: string; slug: string } | null>(
    null,
  );

  useEffect(() => {
    // crypto.subtle exists only in a secure context (https or localhost).
    if (!needsHash || !globalThis.crypto?.subtle) return;
    let live = true;
    void resourceSlug(name).then((slug) => {
      if (live) setHashed({ name, slug });
    });
    return () => {
      live = false;
    };
  }, [name, needsHash]);

  if (!needsHash) return short;
  return hashed?.name === name ? hashed.slug : null;
}

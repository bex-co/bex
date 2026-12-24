/**
 * Remove every key of `store` that starts with one of `prefixes`, but for a
 * value `keep` answers true for. Sign-out uses it to forget what one account
 * left in the browser, so the next account signed in there is never offered it.
 */
export function forgetStorageKeys(
  store: () => Storage,
  prefixes: readonly string[],
  keep?: (value: string) => boolean,
): void {
  if (typeof window === "undefined") return;
  try {
    const target = store();
    const keys = Array.from({ length: target.length }, (_, i) => target.key(i));
    for (const key of keys) {
      if (!key || !prefixes.some((prefix) => key.startsWith(prefix))) continue;
      if (keep?.(target.getItem(key) ?? "")) continue;
      target.removeItem(key);
    }
  } catch {
    // Storage blocked: there is nothing in it to hand to the next account.
  }
}

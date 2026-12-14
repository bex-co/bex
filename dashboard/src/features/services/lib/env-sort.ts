// Render's dashboard bundle (`comparator-PajkGwin.js`, read 2026-12-10) sorts
// environment variable keys, secret-file names, and exported .env entries with
// `Intl.Collator(void 0, { numeric: !0 })`, so `KEY_2` lists before `KEY_10`
// and `DB_URL` before `DBX`.
const ENV_NAME_COLLATOR = new Intl.Collator(undefined, { numeric: true });

/** Compares two environment variable keys or secret-file names naturally. */
export function compareEnvName(a: string, b: string): number {
  return ENV_NAME_COLLATOR.compare(a, b);
}

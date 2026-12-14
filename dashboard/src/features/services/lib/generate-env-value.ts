/**
 * Render's dashboard Generate value: 32 lowercase hex characters from 128
 * cryptographically random bits (Render's `crypto` chunk defaults
 * `cryptoRandomString` to `{ length: 32, type: "hex" }`). The API's
 * `generateValue` stays base64-encoded 256-bit.
 */
export function generateEnvValue(): string {
  const bytes = new Uint8Array(16);
  globalThis.crypto.getRandomValues(bytes);
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join(
    "",
  );
}

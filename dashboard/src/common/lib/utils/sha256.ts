/** The SHA-256 of text's UTF-8 bytes. */
export async function sha256Bytes(text: string): Promise<number[]> {
  const digest = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(text),
  );
  return Array.from(new Uint8Array(digest));
}

/** {@link sha256Bytes} in lower-case hex. */
export async function sha256Hex(text: string): Promise<string> {
  return hex(await sha256Bytes(text));
}

/** Bytes in lower-case hex. */
export function hex(bytes: readonly number[]): string {
  return bytes.map((b) => b.toString(16).padStart(2, "0")).join("");
}

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const PUBLIC_URL = "https://api.example.com/graphql";
const SSR_URL = "http://api.internal.test:8090/graphql";

async function loadConfig(ssr: boolean) {
  vi.stubEnv("SSR", ssr);
  vi.resetModules();
  return (await import("../config")).config;
}

describe("config", () => {
  beforeEach(() => {
    vi.stubEnv("VITE_API_URL", PUBLIC_URL);
    vi.stubEnv("VITE_SSR_API_URL", SSR_URL);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.resetModules();
  });

  it("gives the server the SSR API URL and its REST base", async () => {
    const config = await loadConfig(true);
    expect(config.ssrApiUrl).toBe(SSR_URL);
    expect(config.ssrApiBaseUrl).toBe("http://api.internal.test:8090");
    expect(config.apiUrl).toBe(PUBLIC_URL);
  });

  it("falls back to the public URL on a server with no SSR URL", async () => {
    vi.stubEnv("VITE_SSR_API_URL", "");
    const config = await loadConfig(true);
    expect(config.ssrApiUrl).toBe(PUBLIC_URL);
    expect(config.ssrApiBaseUrl).toBe("https://api.example.com");
  });

  it("shows API clients VITE_PUBLIC_API_URL, else the browser's own base", async () => {
    vi.stubEnv("VITE_PUBLIC_API_URL", "https://api.public.test/");
    expect((await loadConfig(false)).publicApiBaseUrl).toBe(
      "https://api.public.test",
    );
    vi.stubEnv("VITE_PUBLIC_API_URL", "");
    expect((await loadConfig(false)).publicApiBaseUrl).toBe(
      "https://api.example.com",
    );
  });

  it("holds only the public URL in the browser", async () => {
    const config = await loadConfig(false);
    expect(config.ssrApiUrl).toBe(PUBLIC_URL);
    expect(JSON.stringify(config)).not.toContain("api.internal.test");
  });
});

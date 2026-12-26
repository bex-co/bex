import { onTestFinished, vi } from "vitest";

/**
 * For the rest of the test, the stubbed upstream takes each request whose URL
 * contains `path`, carries it out and never answers, as a server does that
 * stalls after its work. Deadlines pass at once instead of after seconds; a
 * request without one waits for good, and its test times out.
 */
export function withholdAnswers(path: string): void {
  const upstream = globalThis.fetch;
  const timeout = AbortSignal.timeout.bind(AbortSignal);
  const deadline = vi
    .spyOn(AbortSignal, "timeout")
    .mockImplementation(() => timeout(5));
  onTestFinished(() => deadline.mockRestore());
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    const answer = await upstream(url, init);
    if (!url.includes(path)) return answer;
    return new Promise<Response>((_, reject) => {
      const signal = init?.signal;
      signal?.addEventListener("abort", () => reject(signal.reason as Error));
    });
  });
}

/**
 * No whole answer came: there was no connection, it broke, or it broke off in
 * the middle of the body. The server may have done what was asked all the same.
 */
export class LostConnectionError extends Error {
  constructor(message = "Network request failed", options?: ErrorOptions) {
    super(message, options);
    this.name = "LostConnectionError";
  }
}

/**
 * `fetch`, whose failures the rest of the app can tell apart: a request that
 * its caller ended is an AbortError, and any other one a LostConnectionError.
 *
 * What `fetch` itself throws says nothing to rely on. It was React Native's
 * TypeError, is Expo's own class since Expo 57, and quotes the phone, partly in
 * its language. A body that breaks off is no error at all on Android, and with
 * chunks not on iOS either: the part that came is handed over as if it were all.
 */
export const request: typeof fetch = async (input, init) => {
  const { signal } = init ?? {};
  const whole = async <T>(step: () => Promise<T>): Promise<T> => {
    let cause: unknown;
    try {
      const value = await step();
      if (!signal?.aborted) return value;
    } catch (error) {
      cause = error;
    }
    if (signal?.aborted)
      throw Object.assign(new Error("request canceled"), {
        name: "AbortError",
      });
    throw new LostConnectionError(undefined, { cause });
  };

  // eslint-disable-next-line no-restricted-syntax -- the one place that calls it
  const response = await whole(() => fetch(input, init));
  const read = response.text.bind(response);
  const isJson = /\bjson\b/i.test(response.headers.get("content-type") ?? "");
  const text = () =>
    whole(async () => {
      const body = await read();
      // An answer that is not a success already says so by its status.
      if (response.ok && isJson) JSON.parse(body);
      return body;
    });
  return Object.assign(response, {
    text,
    json: async () => JSON.parse(await text()),
  });
};

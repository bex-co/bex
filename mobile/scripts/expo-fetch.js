// Expo's own `fetch`, which the app gets in place of React Native's, over a
// stand-in for its native half. What it throws and how it reads a body are thus
// Expo's, and an upgrade that changes either one changes it for the tests.
const { loadAppWith } = require("./load-app");

let native;

class NativeResponse {
  addListener() {}
  removeListener() {}
  removeAllListeners() {}
  get _rawHeaders() {
    return [...this.answer.headers];
  }
  get status() {
    return this.answer.status;
  }
  text() {
    return this.answer.text();
  }
}

class NativeRequest {
  send = native;
  canceled = new AbortController();
  constructor(response) {
    this.response = response;
  }
  async start(url, { method, headers }, body) {
    this.response.answer = await this.send(url, {
      method,
      headers: Object.fromEntries(headers),
      body: body && Buffer.from(body).toString(),
      signal: this.canceled.signal,
    });
  }
  cancel() {
    this.canceled.abort();
  }
}

loadAppWith({
  "./ExpoFetchModule": { ExpoFetchModule: { NativeRequest, NativeResponse } },
});

/** Its requests go to `phone(url, init)`, which answers as `fetch` would. */
exports.expoFetch = (phone) => {
  const { fetch } = require("expo/src/winter/fetch/fetch");
  return (...args) => {
    native = phone;
    return fetch(...args);
  };
};

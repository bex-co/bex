/*
 * Copyright 2026.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import test from "node:test";

import { SecretRedactor, secretValuesFromEnv } from "../src/redact.js";
import { markTurnFailed } from "../src/session.js";
import { tempConfig } from "./helpers.js";

const secret = "sk-live-abc123XYZ";
const redactor = () => new SecretRedactor(new Map([["STRIPE_KEY", secret]]));

const joinDeltas = (parts: Record<string, unknown>[]): string =>
  parts
    .filter((p) => p.type === "text-delta")
    .map((p) => String(p.delta))
    .join("");

// bex-api's redactor for structured results runs the same cases
// (TestSecretRedactionMatchesTheDriversFixture), so a result and the
// transcript replace exactly the same text.
const fixture = JSON.parse(
  readFileSync(
    new URL(
      "../../../backend/internal/agentsessions/testdata/secret-redaction.json",
      import.meta.url,
    ),
    "utf8",
  ),
) as {
  name: string;
  secrets: [string, string][];
  input: unknown;
  want: unknown;
}[];
for (const c of fixture) {
  test(`shared redaction fixture: ${c.name}`, () => {
    const input = structuredClone(c.input);
    const got = new SecretRedactor(new Map(c.secrets)).redactValue(input);
    assert.deepEqual(got, c.want);
    assert.deepEqual(input, c.input, "the input was changed in place");
  });
}

test("secretValuesFromEnv resolves only the named, set env vars", () => {
  const got = secretValuesFromEnv({
    BEX_AGENT_SECRET_NAMES: "A, B,,MISSING",
    A: "alpha-value",
    B: "",
    OTHER: "never-named",
  });
  assert.deepEqual([...got], [["A", "alpha-value"]]);
});

test("tool outputs are scrubbed of the value and its encodings, deeply", () => {
  const r = redactor();
  const b64 = Buffer.from(secret).toString("base64");
  const [out] = r.apply({
    type: "tool-output-available",
    toolCallId: "t1",
    output: {
      stdout: `key=${secret}\nauth=${b64}`,
      url: [`https://x.test/?k=${encodeURIComponent(secret)}`],
    },
  });
  const text = JSON.stringify(out);
  assert.ok(!text.includes(secret), text);
  assert.ok(!text.includes(b64), text);
  assert.match(text, /\[redacted:STRIPE_KEY\]/);
});

test("a value split across deltas never reaches a published part", () => {
  const r = redactor();
  const parts = [
    ...r.apply({ type: "text-start", id: "txt-1" }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: "the key is sk-li" }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: "ve-abc1" }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: "23XYZ, done" }),
    ...r.apply({ type: "text-end", id: "txt-1" }),
  ];
  for (const p of parts)
    assert.ok(!JSON.stringify(p).includes("sk-li"), JSON.stringify(p));
  assert.equal(joinDeltas(parts), "the key is [redacted:STRIPE_KEY], done");
  assert.equal(parts.at(-1)?.type, "text-end");
});

test("a shorter value inside a longer one leaves no fragment of the longer", () => {
  // The inner value completes in the first delta, the outer in the second.
  // Redacting the held tail first would hide the outer value's start, and
  // its "prefix-" and "-suffix" fragments would be published around the
  // inner label instead of the outer value being replaced whole, as a
  // one-shot redaction (and bex-api's) replaces it.
  const secrets = new Map([
    ["INNER", "fixture-inner-1234"],
    ["OUTER", "prefix-fixture-inner-1234-suffix"],
  ]);
  const text = "a prefix-fixture-inner-1234-suffix b";
  const cut =
    text.indexOf("fixture-inner-1234") + "fixture-inner-1234".length + 3;
  const r = new SecretRedactor(secrets);
  const parts = [
    ...r.apply({
      type: "text-delta",
      id: "txt-1",
      delta: text.slice(0, cut),
    }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: text.slice(cut) }),
    ...r.apply({ type: "text-end", id: "txt-1" }),
  ];
  for (const p of parts)
    assert.ok(!JSON.stringify(p).includes("prefix-"), JSON.stringify(p));
  assert.equal(joinDeltas(parts), "a [redacted:OUTER] b");
  assert.equal(
    joinDeltas(parts),
    new SecretRedactor(secrets).redactString(text),
  );
});

test("a padded base64 value split at its padding is replaced whole", () => {
  // The unpadded form completes a delta before the padding arrives; holding
  // it back keeps the padded form, the longer needle, the one replaced.
  const value = "split-padding-value-99";
  const padded = Buffer.from(value, "utf8").toString("base64");
  assert.ok(padded.endsWith("="), padded);
  const cut = padded.length - 1;
  const r = new SecretRedactor(new Map([["TOKEN", value]]));
  const parts = [
    ...r.apply({
      type: "text-delta",
      id: "txt-1",
      delta: padded.slice(0, cut),
    }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: padded.slice(cut) }),
    ...r.apply({ type: "text-end", id: "txt-1" }),
  ];
  assert.equal(joinDeltas(parts), "[redacted:TOKEN]");
});

test("a held tail that never completes a value is released unchanged", () => {
  const r = redactor();
  const parts = [
    ...r.apply({ type: "text-delta", id: "txt-1", delta: "prefix sk-" }),
    ...r.apply({ type: "text-delta", id: "txt-1", delta: "other" }),
    ...r.flush(),
  ];
  assert.equal(joinDeltas(parts), "prefix sk-other");
});

test("no secrets is a pass-through and short values are not scrubbed", () => {
  const part = { type: "text-delta", id: "x", delta: "abc" };
  assert.deepEqual(new SecretRedactor(new Map()).apply(part), [part]);
  const short = new SecretRedactor(new Map([["PIN", "abc"]]));
  assert.equal(short.active, false);
  assert.equal(short.redactString("abc"), "abc");
});

test("a part without a secret is published as is, not copied", () => {
  const r = redactor();
  const part = {
    type: "tool-output-available",
    toolCallId: "t1",
    output: { stdout: "all tests passed", files: ["a.go", "b.go"] },
  };
  const [out] = r.apply(part);
  assert.equal(out, part);
  const touched = { ...part, output: { ...part.output, stdout: secret } };
  const [scrubbed] = r.apply(touched);
  assert.notEqual(scrubbed, touched);
  assert.equal(
    (scrubbed!.output as { files: string[] }).files,
    touched.output.files,
    "an unchanged branch is shared, not copied",
  );
});

test("a failure before the turn starts is recorded without the value", async () => {
  const config = await tempConfig({
    secretValues: new Map([["STRIPE_KEY", secret]]),
  });
  await markTurnFailed(config, new Error(`clone failed: token ${secret}`));
  const status = await readFile(config.statusPath, "utf8");
  assert.ok(!status.includes(secret), status);
  assert.match(status, /\[redacted:STRIPE_KEY\]/);
});

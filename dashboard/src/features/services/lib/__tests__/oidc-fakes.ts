/**
 * Made-up credentials in the shapes Render's OIDC recommendation matches
 * (w1/m701). Each is assembled when the test runs, so this repository never
 * holds a literal in a shape a secret scanner would flag, and none is, or
 * was ever, a real key.
 */
const OPENAI_MARKER = ["T3Blbk", "FJ"].join("");

export const FAKE = {
  anthropic: ["sk", "ant", "fake01", "x".repeat(24)].join("-"),
  openai: ["sk", "proj", `fake${OPENAI_MARKER}fake`].join("-"),
  aws: ["AK", "IA", "FAKE".repeat(4)].join(""),
  awsTemporary: ["AS", "IA", "FAKE".repeat(4)].join(""),
  openaiAdmin: ["sk", "admin", "fake"].join("-"),
  anthropicAdmin: ["sk", "ant", "admin01", "fake"].join("-"),
  openRouter: ["sk", "or", "v1", "fake"].join("-"),
  groq: ["gsk", "fake"].join("_"),
  serviceAccount: JSON.stringify(
    { type: ["service", "account"].join("_"), private_key: "fake" },
    null,
    2,
  ),
} as const;

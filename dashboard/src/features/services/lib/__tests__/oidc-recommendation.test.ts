import { describe, expect, it } from "vitest";
import {
  detectOidcProviders,
  isOidcProvider,
  type OidcRow,
} from "../oidc-recommendation";
import { FAKE } from "./oidc-fakes";

// Render's rules, case by case (docs/render-artifacts/service-environment-page.md
// § OIDC recommendation). Every value is a made-up one from oidc-fakes.
const variables = (...rows: Array<[string, string | null]>): OidcRow[] =>
  rows.map(([key, value]) => ({ key, value }));
const found = (rows: OidcRow[], isFile = false) =>
  detectOidcProviders(rows, { isFile });

describe("detectOidcProviders: key names (a masked value is judged by its key)", () => {
  it.each([
    ["OPENAI_API_KEY", "openai"],
    ["openai_api_key", "openai"],
    ["OPENAI_KEY", "openai"],
    ["MY_OPENAI_SERVICE_TOKEN", "openai"],
    ["OPENAI_CLIENT_SECRET", "openai"],
    ["ANTHROPIC_API_KEY", "anthropic"],
    ["CLAUDE_API_KEY", "anthropic"],
    ["APP_CLAUDE_TOKEN", "anthropic"],
    ["AWS_ACCESS_KEY_ID", "aws"],
    ["AWS_SECRET_ACCESS_KEY", "aws"],
    ["S3_AWS_ACCESS_KEY_ID", "aws"],
    ["GOOGLE_APPLICATION_CREDENTIALS", "gcp"],
    ["GCP_SERVICE_ACCOUNT", "gcp"],
    ["GCP_SERVICE_ACCOUNT_KEY_JSON", "gcp"],
    ["GCLOUD_SA_KEY", "gcp"],
    ["GOOGLE_CREDENTIALS_JSON", "gcp"],
  ])("%s → %s", (key, provider) => {
    expect(found(variables([key, null]))).toEqual([provider]);
  });

  it.each([
    // Azure's keys and admin keys are not what Managed OIDC replaces.
    "AZURE_OPENAI_API_KEY",
    "MY_AZURE_OPENAI_KEY",
    "OPENAI_ADMIN_KEY",
    "ADMIN_ANTHROPIC_API_KEY",
    "CLAUDE_ADMIN_TOKEN",
    // Not a credential, or not one of the four.
    "OPENAI_BASE_URL",
    "OPENAIKEY",
    "NOTOPENAI_API_KEY",
    "AWS_REGION",
    "AWS_ROLE_ARN",
    "GOOGLE_API_KEY",
    "GCP_PROJECT",
    "",
  ])("%s → none", (key) => {
    expect(found(variables([key, null]))).toEqual([]);
  });
});

describe("detectOidcProviders: values", () => {
  it.each([
    ["LLM", FAKE.anthropic, "anthropic"],
    ["LLM", FAKE.openai, "openai"],
    ["KEY_ID", FAKE.aws, "aws"],
    ["BLOB", FAKE.serviceAccount, "gcp"],
    // Surrounding whitespace is trimmed, as Render's is.
    ["LLM", `  ${FAKE.openai}\n`, "openai"],
  ])("%s holding a %s-shaped value", (key, value, provider) => {
    expect(found(variables([key, value]))).toEqual([provider]);
  });

  it("a value's class beats its key name", () => {
    expect(found(variables(["ANTHROPIC_API_KEY", FAKE.openai]))).toEqual([
      "openai",
    ]);
    expect(found(variables(["OPENAI_API_KEY", FAKE.aws]))).toEqual(["aws"]);
  });

  it.each([
    ["OPENAI_API_KEY", FAKE.openaiAdmin],
    ["ANTHROPIC_API_KEY", FAKE.anthropicAdmin],
    ["OPENAI_API_KEY", FAKE.openRouter],
    ["ANTHROPIC_API_KEY", FAKE.groq],
  ])("%s holding an admin, OpenRouter or Groq value → none", (key, value) => {
    expect(found(variables([key, value]))).toEqual([]);
  });

  it("a value matching nothing leaves the key name to decide", () => {
    expect(found(variables(["OPENAI_API_KEY", "not-a-key"]))).toEqual([
      "openai",
    ]);
    expect(found(variables(["MESSAGE", "not-a-key"]))).toEqual([]);
  });
});

describe("detectOidcProviders: temporary AWS credentials suppress AWS", () => {
  it("an AWS_SESSION_TOKEN key", () => {
    expect(
      found(
        variables(
          ["AWS_ACCESS_KEY_ID", null],
          ["AWS_SECRET_ACCESS_KEY", null],
          ["OPENAI_API_KEY", null],
          ["aws_session_token", null],
        ),
      ),
    ).toEqual(["openai"]);
  });

  it("an ASIA… value, which is also no provider of its own", () => {
    expect(
      found(
        variables(
          ["AWS_ACCESS_KEY_ID", FAKE.awsTemporary],
          ["OTHER", FAKE.aws],
        ),
      ),
    ).toEqual([]);
  });

  it("a deleted row neither counts nor suppresses", () => {
    expect(
      found([
        { key: "AWS_ACCESS_KEY_ID", value: null },
        { key: "AWS_SESSION_TOKEN", value: null, deleted: true },
        { key: "OPENAI_API_KEY", value: null, deleted: true },
      ]),
    ).toEqual(["aws"]);
  });
});

describe("detectOidcProviders: secret files", () => {
  it.each([
    "service-account.json",
    "service_account.json",
    "serviceaccount.JSON",
    "my-gcp-key.json",
    "gcloud.json",
  ])("a file named %s → gcp", (name) => {
    expect(found([{ key: name, value: null }], true)).toEqual(["gcp"]);
  });

  it("a service account's JSON key under any name → gcp", () => {
    expect(
      found([{ key: "credentials.json", value: FAKE.serviceAccount }], true),
    ).toEqual(["gcp"]);
  });

  it("a variable's key-name and value rules do not apply to files", () => {
    expect(
      found(
        [
          { key: "OPENAI_API_KEY", value: FAKE.openai },
          { key: "credentials.json", value: null },
          { key: "service-account.txt", value: null },
        ],
        true,
      ),
    ).toEqual([]);
  });
});

describe("detectOidcProviders: several providers", () => {
  it("lists each once, in the order found", () => {
    expect(
      found(
        variables(
          ["AWS_SECRET_ACCESS_KEY", null],
          ["ANTHROPIC_API_KEY", null],
          ["AWS_ACCESS_KEY_ID", null],
          ["GOOGLE_APPLICATION_CREDENTIALS", null],
          ["OPENAI_API_KEY", null],
        ),
      ),
    ).toEqual(["aws", "anthropic", "gcp", "openai"]);
  });
});

describe("isOidcProvider", () => {
  it("accepts Render's four ids only", () => {
    for (const id of ["openai", "anthropic", "aws", "gcp"]) {
      expect(isOidcProvider(id)).toBe(true);
    }
    for (const id of ["azure", "AWS", "", null, 1]) {
      expect(isOidcProvider(id)).toBe(false);
    }
  });
});

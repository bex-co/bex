import type { CodegenConfig } from "@graphql-codegen/cli";
import { config as dotenvConfig } from "dotenv";

dotenvConfig({ path: ".env" });

const apiUrl = `${process.env.EXPO_PUBLIC_BEX_API_URL ?? "http://localhost:8090"}/graphql`;
// The backend's checked-in schema, which a bex-api test keeps equal to the
// served one.
const goldenSchema = "../lego/backend/internal/api/testdata/schema.graphql";
const schemaJSON = process.env.SCHEMA_JSON;
const token = process.env.CODEGEN_BEARER_TOKEN;

const config: CodegenConfig = {
  overwrite: true,
  schema: schemaJSON
    ? schemaJSON
    : token
      ? [{ [apiUrl]: { headers: { Authorization: `Bearer ${token}` } } }]
      : goldenSchema,
  documents: ["src/**/*.graphql"],
  generates: {
    "src/generated-graphql/index.ts": {
      // typescript-operations v6 emits the schema enums/input objects used by
      // documents. Running the full typescript schema plugin in this same file
      // would emit those names twice as soon as a query selects an enum.
      plugins: ["typescript-operations", "typed-document-node"],
      config: {
        avoidOptionals: { field: true, inputValue: false },
        defaultScalarType: "unknown",
        // The golden schema has no descriptions, and rewording one in the
        // backend must not make these types stale.
        disableDescriptions: true,
        scalars: {
          DateTimeISO: "string",
          JSONObject: "Record<string, unknown>",
        },
        nonOptionalTypename: true,
        skipTypeNameForRoot: true,
        useTypeImports: true,
      },
    },
  },
};

export default config;

// `yarn codegen`: writes src/graphql/ (its tests aside) from the schema and
// the src/**/*.graphql files codegen.ts names, in the directory it runs in.
// The output is not committed. `yarn typecheck` runs this first, and
// server/graphql-codegen.ts runs it for every Vite and Vitest command.
//
// Two commands started together both write here, so each file is replaced in
// one step, one whose content is unchanged is left alone (a dev server does not
// reload), and a file no document produces any more is removed.
import {
  mkdir,
  readdir,
  readFile,
  rename,
  rm,
  writeFile,
} from "node:fs/promises";
import { existsSync } from "node:fs";
import { basename, join } from "node:path";
import { fileURLToPath } from "node:url";
import { generate, loadCodegenConfig } from "@graphql-codegen/cli";

const DOCUMENTS_DIR = "src/graphql/documents";

async function replaceIfChanged(path, content) {
  if ((await readFile(path, "utf8").catch(() => null)) === content) return 0;
  const partial = `${path}.${process.pid}.tmp`;
  await writeFile(partial, content);
  await rename(partial, path);
  return 1;
}

async function main() {
  const { config } = await loadCodegenConfig({
    configFilePath: fileURLToPath(new URL("../codegen.ts", import.meta.url)),
  });
  if (typeof config.schema === "string" && !existsSync(config.schema)) {
    throw new Error(`the GraphQL schema is missing: ${config.schema}`);
  }
  const files = await generate({ ...config, silent: true }, false);

  await mkdir(DOCUMENTS_DIR, { recursive: true });
  const written = await Promise.all(
    files.map((file) => replaceIfChanged(file.filename, file.content)),
  );

  const current = new Set(files.map((file) => basename(file.filename)));
  const stale = (await readdir(DOCUMENTS_DIR)).filter(
    (name) => name.endsWith(".ts") && !current.has(name),
  );
  await Promise.all(
    stale.map((name) => rm(join(DOCUMENTS_DIR, name), { force: true })),
  );

  const changed = written.reduce((sum, one) => sum + one, 0);
  if (changed + stale.length > 0) {
    console.log(
      `codegen: ${changed} of ${files.length} files in src/graphql written, ${stale.length} removed`,
    );
  }
}

main().catch((error) => {
  // Both outputs report a problem they share, such as an unreadable schema.
  const messages = (error.errors ?? [error]).map(({ message }) => message);
  console.error(`codegen: ${[...new Set(messages)].join("\n\n")}`);
  process.exitCode = 1;
});

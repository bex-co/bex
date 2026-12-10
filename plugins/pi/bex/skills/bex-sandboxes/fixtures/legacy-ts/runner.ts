import { writeFile } from "node:fs/promises";
import { Render } from "@renderinc/sdk";

const sandboxes = new Render({ baseUrl: "https://api.bex.co", token: process.env.BEX_API_KEY }).sandboxes;

export async function runUntrustedJob() {
  const sandbox = await sandboxes.create({
    timeoutSeconds: 600,
    idleTimeoutSeconds: 300,
    networkPolicy: {
      default: "deny",
      allowedDomains: ["registry.npmjs.org"],
    },
  } as any);

  await sandboxes.waitUntilRunning(sandbox.id, { timeoutMs: 120_000 });
  await (sandboxes as any).copyTo(sandbox.id, {
    localPath: "./app",
    remotePath: "/app",
  });

  const { exitCode } = await sandboxes.exec(sandbox.id, "cd /app && npm test").result();
  if (exitCode !== 0) {
    throw new Error(`Tests failed: ${exitCode}`);
  }

  const report = await sandboxes.download(sandbox.id, "/tmp/report.json");
  await writeFile("./report.json", report.data);
  await sandboxes.terminate(sandbox.id);
}

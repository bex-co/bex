import { spawn } from "node:child_process";

export interface Command {
  name: string;
  source: string;
  sourceInfo?: { path?: string };
}

/**
 * Starts the real Pi at `pi` over RPC with no session, asks which commands it loaded, and ends it.
 * `env` carries no provider credentials: the run sends no prompt, and must not reach a model.
 */
export function piCommands(pi: string, cwd: string, env: NodeJS.ProcessEnv): Promise<Command[]> {
  return new Promise((resolve, reject) => {
    const child = spawn(pi, ["--mode", "rpc", "--no-session"], { cwd, env });
    let out = "";
    child.stdout.on("data", (chunk: Buffer) => {
      out += chunk.toString();
      for (const line of out.split("\n").slice(0, -1)) {
        const record = JSON.parse(line) as { id?: string; data?: { commands: Command[] } };
        if (record.id === "c1" && record.data) {
          child.stdin.end();
          resolve(record.data.commands);
        }
      }
    });
    child.on("error", reject);
    child.on("exit", (code) => reject(new Error(`pi exited ${code} before answering`)));
    child.stdin.write(`${JSON.stringify({ id: "c1", type: "get_commands" })}\n`);
  });
}

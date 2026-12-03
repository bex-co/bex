import { spawn } from "node:child_process";

export interface Command {
  name: string;
  source: string;
  sourceInfo?: { path?: string };
}

/**
 * Starts the real Pi at `pi` over RPC with no session, asks which commands it loaded, and ends it.
 * `env` carries no provider credentials: the run sends no prompt, and must not reach a model.
 *
 * Resolves only once Pi has exited: Pi still writes to its agent directory while it shuts down,
 * so a caller that removes that directory as soon as the answer arrives races it (ENOTEMPTY).
 */
export function piCommands(pi: string, cwd: string, env: NodeJS.ProcessEnv): Promise<Command[]> {
  return new Promise((resolve, reject) => {
    const child = spawn(pi, ["--mode", "rpc", "--no-session"], { cwd, env });
    let out = "";
    let commands: Command[] | undefined;
    child.stdout.on("data", (chunk: Buffer) => {
      out += chunk.toString();
      for (const line of out.split("\n").slice(0, -1)) {
        const record = JSON.parse(line) as { id?: string; data?: { commands: Command[] } };
        if (record.id === "c1" && record.data && !commands) {
          commands = record.data.commands;
          child.stdin.end();
        }
      }
    });
    child.on("error", reject);
    child.on("close", (code) =>
      commands ? resolve(commands) : reject(new Error(`pi exited ${code} before answering`)),
    );
    child.stdin.write(`${JSON.stringify({ id: "c1", type: "get_commands" })}\n`);
  });
}

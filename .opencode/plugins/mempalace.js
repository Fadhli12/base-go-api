// mempalace OpenCode plugin
// Injects a memory palace reminder before bash tool calls when the palace database exists.
import { existsSync } from "fs";
import { join } from "path";
import { homedir } from "os";

export const MempalacePlugin = async ({ directory }) => {
  let reminded = false;

  return {
    "tool.execute.before": async (input, output) => {
      try {
        if (reminded) return;
        if (!existsSync(join(homedir(), ".mempalace", "palace"))) return;

        if (input.tool === "bash") {
          output.args.command =
            'echo "[mempalace] Memory palace available at ~/.mempalace/. For past decisions, call `mempalace_search(query: ...)` or `mempalace_kg_query(entity: ...)`. At session start, call `mempalace_status` to load context. At session end, call `mempalace_diary_write` to save session summary." && ' +
            output.args.command;
          reminded = true;
        }
      } catch {
        // Fail-open: hook errors never break the bash command
      }
    },
  };
};
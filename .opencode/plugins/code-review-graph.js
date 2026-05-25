// code-review-graph OpenCode plugin
// Injects a knowledge graph reminder before bash tool calls when the graph database exists.
import { existsSync } from "fs";
import { join } from "path";

export const CodeReviewGraphPlugin = async ({ directory }) => {
  let reminded = false;

  return {
    "tool.execute.before": async (input, output) => {
      try {
        if (reminded) return;
        if (!existsSync(join(directory, ".code-review-graph", "graph.db"))) return;

        if (input.tool === "bash") {
          output.args.command =
            'echo "[code-review-graph] Knowledge graph available. For targeted code context, use `get_minimal_context_tool` first (~100 tokens). For reviews, use `detect_changes_tool` + `get_impact_radius_tool` instead of reading full files. Query relationships with `query_graph_tool(pattern: callers_of|callees_of|imports_of, target: ...)`." && ' +
            output.args.command;
          reminded = true;
        }
      } catch {
        // Fail-open: hook errors never break the bash command
      }
    },
  };
};
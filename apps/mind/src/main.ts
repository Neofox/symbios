import OpenAI from "openai";
import { fromOpenAI } from "./openai/client.ts";
import { OpenAIMindProvider } from "./openai/provider.ts";
import { MindRouter } from "./provider.ts";
import { RuleBasedMindProvider } from "./rule-based.ts";
import { createMindServer } from "./server.ts";

function log(level: "info" | "warn" | "error", msg: string, fields: Record<string, unknown> = {}): void {
  process.stderr.write(`${JSON.stringify({ time: new Date().toISOString(), level, msg: `mind: ${msg}`, ...fields })}\n`);
}

const token = process.env.SYMBIOS_MIND_TOKEN ?? "";
if (token.length < 24) {
  log("error", "SYMBIOS_MIND_TOKEN must be set (at least 24 characters)");
  process.exit(1);
}
const [host = "127.0.0.1", portText = "8090"] = (process.env.SYMBIOS_MIND_ADDR ?? "127.0.0.1:8090").split(/:(?=\d+$)/);
const port = Number(portText);

const forceRules = process.env.SYMBIOS_MIND_PROVIDER === "rule_based";
const apiKey = process.env.OPENAI_API_KEY;
let inference: OpenAIMindProvider | undefined;
if (!forceRules && apiKey) {
  inference = new OpenAIMindProvider({ client: fromOpenAI(new OpenAI({ apiKey, maxRetries: 0 })) });
}
log(inference ? "info" : "warn", inference ? "inference enabled for budgeted requests" : "inference disabled; rule-based only");

const server = createMindServer({ provider: new MindRouter(new RuleBasedMindProvider(), inference), token, log });
server.listen(port, host, () => log("info", "listening", { addr: `${host}:${port}` }));

for (const sig of ["SIGINT", "SIGTERM"] as const) {
  process.once(sig, () => {
    server.close(() => process.exit(0));
    setTimeout(() => process.exit(0), 5_000).unref();
  });
}

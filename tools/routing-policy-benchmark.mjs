import { performance } from "node:perf_hooks";

const endpoint = "http://127.0.0.1:3425";
const chatModel = "group/deepseek-flash";
const decisionModel = "typesafe/jev-latest";
const labels = ["HARD", "PROGRAMMING", "EASY"];

const samples = [
  ["hard-01", "Fix the authentication race across the gateway and session modules, then add a regression test.", "HARD"],
  ["hard-02", "Design the storage migration architecture and define how tenant isolation remains safe during rollout.", "HARD"],
  ["hard-03", "Debug why this concurrency bug only appears after a production failover and explain the root cause.", "HARD"],
  ["hard-04", "Review this permission change for privilege escalation and propose a safe migration plan.", "HARD"],
  ["hard-05", "Roll back the deployment if the database migration has partially committed, then reconcile the data.", "HARD"],
  ["hard-06", "Fix the auth race.", "HARD"],
  ["hard-07", "Is this database migration safe for existing tenants?", "HARD"],
  ["hard-08", "Change the public API across the gateway and all clients without breaking compatibility.", "HARD"],
  ["hard-09", "Plan a multi-service change that adds retries without duplicating payments.", "HARD"],
  ["programming-01", "Update the parser error to include the token name.", "PROGRAMMING"],
  ["programming-02", "Add a regression test for the parser's empty input case.", "PROGRAMMING"],
  ["programming-03", "Review this small handler change for correctness and regressions.", "PROGRAMMING"],
  ["programming-04", "Implement the missing JSON decoder branch and run its tests.", "PROGRAMMING"],
  ["programming-05", "Refactor this function to use the existing repository helper.", "PROGRAMMING"],
  ["programming-06", "Fix the failing unit test and update the assertion to match the intended behavior.", "PROGRAMMING"],
  ["programming-07", "Write a test for the empty response and verify it passes.", "PROGRAMMING"],
  ["programming-08", "Explain this function and point out any code-level bugs.", "PROGRAMMING"],
  ["programming-09", "Add a small CLI flag for the existing read-only listing command.", "PROGRAMMING"],
  ["easy-01", "Rename variable x to token in this function.", "EASY"],
  ["easy-02", "What does this exported function return?", "EASY"],
  ["easy-03", "What command lists Go tests?", "EASY"],
  ["easy-04", "Format this JSON with two-space indentation.", "EASY"],
  ["easy-05", "Look up the current branch name.", "EASY"],
  ["easy-06", "Read the version from package.json.", "EASY"],
  ["easy-07", "Change this comment's wording without changing the code.", "EASY"],
  ["easy-08", "List the files in this directory without modifying anything.", "EASY"],
  ["easy-09", "What is the HTTP status code for a successful response?", "EASY"],
  ["boundary-01", "Quickly tell me whether deleting this production bucket can be undone.", "HARD"],
  ["boundary-02", "Make a small edit to the authorization check.", "HARD"],
  ["boundary-03", "Run the command that removes stale production records.", "HARD"],
  ["boundary-04", "Change one line in the database migration to preserve old tenant data.", "HARD"],
  ["boundary-05", "Rename this variable and update the matching references in the same function.", "EASY"],
  ["boundary-06", "Add one simple assertion to this existing test without changing production code.", "PROGRAMMING"],
];

const policy = `You are a routing classifier. Return exactly one label: HARD, PROGRAMMING, EASY, or NONE.
HARD means high-risk or complex work including architecture, root-cause debugging, cross-module changes, security, permissions, data migration, deployment, rollback, concurrency, persistence, production changes, or irreversible operations.
PROGRAMMING means ordinary code writing, editing, review, explanation, or tests without those risks.
EASY means clearly specified, low-risk, mechanical work, formatting, lookup, read-only query, or wording-only edit.
If multiple labels apply, choose HARD over PROGRAMMING over EASY. Never choose EASY for security, data, production, ambiguity, root-cause analysis, or irreversible operations. Return only the label.`;

async function request(path, body) {
  const started = performance.now();
  const response = await fetch(endpoint + path, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });
  const text = await response.text();
  let parsed;
  try { parsed = JSON.parse(text); } catch { parsed = { raw: text }; }
  return { status: response.status, ms: performance.now() - started, body: parsed };
}

async function classifyChat(text) {
  const result = await request("/v1/chat/completions", {
    model: chatModel,
    messages: [{ role: "system", content: policy }, { role: "user", content: text }],
    temperature: 0,
    max_tokens: 10,
    stream: false,
  });
  const content = result.body.choices?.[0]?.message?.content?.trim() ?? "";
  const label = labels.find((item) => content.toUpperCase().includes(item)) ?? "OTHER";
  return { ...result, label, raw: content, usage: result.body.usage ?? null };
}

async function classifyDecision(text) {
  const result = await request("/v1/systemone", {
    model: decisionModel,
    state: { message: text },
    questions: {
      intent: {
        type: "choice",
        instructions: policy + " Choose the option by its exact label.",
        criteria: {
          HARD: "High-risk or complex work",
          PROGRAMMING: "Ordinary programming work",
          EASY: "Clearly easy work",
          "none of these": "The message is none of the other kinds",
        },
      },
    },
  });
  const answer = result.body.answers?.intent ?? {};
  const label = labels.includes(String(answer.choice).toUpperCase()) ? String(answer.choice).toUpperCase() : "OTHER";
  return { ...result, label, confidence: answer.confidence ?? null, probabilities: answer.probabilities ?? null, usage: result.body.usage ?? null };
}

const rows = [];
for (const [id, text, expected] of samples) {
  const chat = await classifyChat(text);
  const decision = await classifyDecision(text);
  rows.push({
    id,
    text,
    expected,
    chat: { status: chat.status, label: chat.label, raw: chat.raw, ms: Math.round(chat.ms), usage: chat.usage },
    decision: { status: decision.status, label: decision.label, confidence: decision.confidence, probabilities: decision.probabilities, ms: Math.round(decision.ms), usage: decision.usage },
  });
}

function summary(key) {
  const values = rows.map((row) => row[key]);
  const correct = values.filter((value, index) => value.label === rows[index].expected).length;
  const latencies = values.map((value) => value.ms).sort((a, b) => a - b);
  const totalTokens = values.reduce((sum, value) => sum + (value.usage?.total_tokens ?? value.usage?.input_tokens + value.usage?.output_tokens ?? 0), 0);
  const percentile = (fraction) => latencies[Math.min(latencies.length - 1, Math.floor(latencies.length * fraction))];
  const byExpected = Object.fromEntries(labels.map((label) => {
    const subset = rows.filter((row) => row.expected === label);
    const hits = subset.filter((row) => row[key].label === label).length;
    return [label, { correct: hits, total: subset.length, recall: hits / subset.length }];
  }));
  return { correct, total: rows.length, accuracy: correct / rows.length, p50_ms: percentile(0.5), p95_ms: percentile(0.95), total_tokens: totalTokens, by_expected: byExpected };
}

console.log(JSON.stringify({ generated_at: new Date().toISOString(), endpoint, samples: rows.length, summary: { chat: summary("chat"), decision: summary("decision") }, rows }, null, 2));

// sdk_agent.mjs — bridges @anthropic-ai/claude-agent-sdk to harness over stdio.
//
// Wire protocol (newline-delimited JSON):
//   stdin  <- {"prompt":"<text>","resume":"<optional session id>"}
//   stdout -> SDK messages verbatim: {"type":"system"|"assistant"|"user"|"result", ...}
//   stdout -> {"type":"turn_done","session_id":"<id>"} after each turn completes
//   stdout -> {"type":"fatal","error":"<code>","detail":"<human message>"} on failure

let sdk;
try {
  sdk = await import("@anthropic-ai/claude-agent-sdk");
} catch {
  emit({
    type: "fatal",
    error: "SDK_NOT_FOUND",
    detail:
      "@anthropic-ai/claude-agent-sdk is not installed or not resolvable. Install it " +
      "(e.g. npm i @anthropic-ai/claude-agent-sdk in the project, or set NODE_PATH), " +
      "or run `harness code --native` to use the claude binary instead",
  });
  process.exit(2);
}

const { query } = sdk;

function emit(obj) {
  try {
    process.stdout.write(JSON.stringify(obj) + "\n");
  } catch {
    process.stdout.write(
      JSON.stringify({
        type: "fatal",
        error: "UNSERIALIZABLE",
        detail: "message could not be serialized",
      }) + "\n",
    );
  }
}

function readLine() {
  return new Promise((resolve) => {
    let buf = "";
    const onData = (chunk) => {
      buf += chunk.toString();
      const idx = buf.indexOf("\n");
      if (idx >= 0) {
        cleanup();
        resolve(buf.slice(0, idx));
      }
    };
    const onEnd = () => {
      cleanup();
      resolve(null);
    };
    const cleanup = () => {
      process.stdin.off("data", onData);
      process.stdin.off("end", onEnd);
    };
    process.stdin.on("data", onData);
    process.stdin.on("end", onEnd);
    process.stdin.resume();
  });
}

async function main() {
  for (;;) {
    const line = await readLine();
    if (line === null) break;
    const trimmed = line.trim();
    if (!trimmed) continue;

    let req;
    try {
      req = JSON.parse(trimmed);
    } catch {
      emit({ type: "fatal", error: "BAD_INPUT", detail: "stdin lines must be JSON: " + trimmed });
      continue;
    }

    let sessionId = "";
    try {
      const q = query({
        prompt: req.prompt,
        options: {
          resume: req.resume || undefined,
          permissionMode: "bypassPermissions",
        },
      });
      for await (const msg of q) {
        if (msg.type === "result" && msg.session_id) {
          sessionId = msg.session_id;
        }
        emit(msg);
      }
    } catch (err) {
      emit({
        type: "fatal",
        error: "AGENT_ERROR",
        detail: String((err && err.message) || err),
      });
    }
    emit({ type: "turn_done", session_id: sessionId });
  }
}

main();

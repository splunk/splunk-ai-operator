# Full AgentRuntime run, sent from inside the AgentRuntime pod to its own port 8080.
# Prints the exact request and every streamed response line with the MCP token masked, then a
# one-line verdict. Exit 0 only if the run completed without error, the MCP tool call succeeded
# and the answer is nonempty.
# argv: <label> <model> <api_base> <max_tokens> [reasoning_effort]
# stdin: "<mcp url>\n<mcp token>\n"
import json, sys, time, uuid, urllib.request
label, model, api_base, max_tokens = sys.argv[1:5]
effort = sys.argv[5] if len(sys.argv) > 5 else None
url, tok = [sys.stdin.readline().strip() for _ in range(2)]
mask = lambda s: s.replace(tok, "<MPR196_MCP_TOKEN>") if tok else s
tid = f"mpr196-{label}-" + uuid.uuid4().hex[:8]
ep = f"http://127.0.0.1:8080/system/ai-agent-runtime/v1/threads/{tid}/runs:json-stream"
llm = {"provider": "custom", "model": model, "api_base": api_base, "api_key": "unused",
       "response_variability": 0, "max_tokens": int(max_tokens)}
if effort:
    llm["reasoning_effort"] = effort
body = {"agentId": "agent-builder", "screenId": "mpr196-fixture", "tenant": {"name": "mpr196", "tier": "standard"},
        "content": "Use the splunk_run_query tool to run the search `index=mpr196_fixture | stats count` with "
                   "earliest_time 0 (all time), then tell me the count in one sentence.",
        "custom": {"system_prompt": "You are a Splunk assistant. Use the provided tools to answer.", "llm": llm,
                   "mcps": [{"name": "splunk", "type": "splunk", "tools": ["splunk_run_query", "splunk_get_user_info"],
                             "connection_details": {"transport": "streamable_http", "url": url,
                                                    "auth": {"type": "bearer", "token": tok},
                                                    "verify_ssl": False, "timeout": 60}}]}}
print("=== REQUEST"); print(f"POST {ep}"); print("Content-Type: application/json"); print()
print(mask(json.dumps(body, indent=2)))
t = time.time(); last = None; n = 0
req = urllib.request.Request(ep, json.dumps(body).encode(), {"Content-Type": "application/json"})
with urllib.request.urlopen(req, timeout=600) as r:
    print(); print("=== RESPONSE"); print(f"HTTP {r.status}")
    for k, v in r.headers.items():
        print(f"{k}: {v}")
    print()
    for line in r:
        s = line.decode(errors="replace").rstrip("\n")
        if s.strip():
            n += 1; print(mask(s))
            if s.startswith("data: "):
                last = json.loads(s[6:])
elapsed = time.time() - t
print(); print(f"=== {n} stream lines, {elapsed:.1f}s")
cr = (last or {}).get("custom_response", {})
tools = cr.get("tool_invocations", [])
# The Splunk result itself, as the tool returned it to the agent: the fixture index holds 5 events.
tool_results = " ".join(str(m.get("content")) for m in cr.get("messages", []) if m.get("role") == "tool")
count5 = '"count":"5"' in tool_results.replace("\\", "").replace(" ", "")
ok = bool(last) and last.get("status") == "completed" and not last.get("error") \
     and any(x.get("name") == "splunk_run_query" and x.get("tool_call_status") == "success" for x in tools) \
     and count5 and bool((last.get("response") or "").strip())
print(f"=== VERDICT {'PASS' if ok else 'FAIL'} label={label} model={model} {elapsed:.1f}s "
      f"tools={[(x.get('name'), x.get('tool_call_status')) for x in tools]} splunk_count_5={count5} "
      f"response={(last or {}).get('response')!r}")
sys.exit(0 if ok else 1)

# Direct Splunk MCP probe. Reads "<url>\n<token>\n<nomcp_token>" from stdin. Never prints tokens.
import json, ssl, sys, time, urllib.request, urllib.error
url, tok, nomcp = [sys.stdin.readline().strip() for _ in range(3)]
ctx = ssl._create_unverified_context()  # Splunk mgmt cert is SplunkServerDefaultCert (self-signed CA, hostname not in cert)
host = url.split("/")[2]
def call(method, params=None, token=None, rid=1):
    body = {"jsonrpc": "2.0", "method": method, "id": rid}
    if params is not None: body["params"] = params
    h = {"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Host": host}
    if token: h["Authorization"] = "Bearer " + token
    t = time.time()
    try:
        r = urllib.request.urlopen(urllib.request.Request(url, json.dumps(body).encode(), h), timeout=60, context=ctx)
        code, data = r.status, r.read()
    except urllib.error.HTTPError as e:
        code, data = e.code, e.read()
    try: j = json.loads(data) if data else None
    except Exception: j = {"raw": data[:200].decode(errors="replace")}
    return code, j, time.time() - t
def err(j): return (j or {}).get("error", {}).get("message", "")[:110]
print("== negative cases")
c, j, d = call("ping"); print(f"ping (no auth): HTTP {c} {('error: '+err(j)) if j and 'error' in j else 'ok'}")
c, j, d = call("tools/list"); print(f"tools/list, no token: HTTP {c} {err(j)}")
c, j, d = call("tools/list", token="not-a-real-token"); print(f"tools/list, invalid token: HTTP {c} {err(j)}")
c, j, d = call("tools/list", token=nomcp); print(f"tools/list, valid token of user without mcp_tool_execute: HTTP {c} {err(j)}")
print("== positive cases (user mpr196-mcp)")
c, j, d = call("initialize", {"protocolVersion": "2025-06-18", "capabilities": {}, "clientInfo": {"name": "mpr196-probe", "version": "1"}}, tok)
r = (j or {}).get("result", {}); print(f"initialize: HTTP {c} protocol={r.get('protocolVersion')} server={r.get('serverInfo')} {d:.2f}s")
c, j, d = call("tools/list", {}, tok, 2); tools = [t["name"] for t in (j or {}).get("result", {}).get("tools", [])]
print(f"tools/list: HTTP {c} {len(tools)} tools {d:.2f}s; includes splunk_run_query={'splunk_run_query' in tools} splunk_get_user_info={'splunk_get_user_info' in tools}")
def tool(name, args, rid):
    c, j, d = call("tools/call", {"name": name, "arguments": args}, tok, rid)
    res = (j or {}).get("result", {}); txt = " ".join(x.get("text", "") for x in res.get("content", []) if isinstance(x, dict))
    return c, res.get("isError"), txt, err(j), d
c, ie, txt, e, d = tool("splunk_get_user_info", {}, 3)
try:
    u = json.loads(txt); u = u.get("results", u); u = u[0] if isinstance(u, list) and u else u
    print(f"splunk_get_user_info: HTTP {c} isError={ie} username={u.get('username')} roles={u.get('roles')} {d:.2f}s")
except Exception: print(f"splunk_get_user_info: HTTP {c} isError={ie} {txt[:200]} {e} {d:.2f}s")
# All time: the fixture's 5 events are ingested once, so a relative window would age them out.
c, ie, txt, e, d = tool("splunk_run_query", {"query": "index=mpr196_fixture | stats count", "earliest_time": "0"}, 4)
print(f"splunk_run_query (index=mpr196_fixture | stats count): HTTP {c} isError={ie} result={txt[:160]!r} {e} {d:.2f}s")
c, ie, txt, e, d = tool("splunk_run_query", {"query": "index=_internal | head 1 | stats count", "earliest_time": "-1h"}, 5)
print(f"splunk_run_query (index=_internal, not allowed for the role): HTTP {c} isError={ie} result={txt[:160]!r} {e} {d:.2f}s")
c, ie, txt, e, d = tool("splunk_run_query", {"query": "index=mpr196_fixture | outputlookup mpr196_x.csv", "earliest_time": "0"}, 6)
print(f"splunk_run_query (outputlookup, a write command): HTTP {c} isError={ie} result={txt[:160]!r} {e} {d:.2f}s")

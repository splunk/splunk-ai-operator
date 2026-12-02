# Direct inference probe of an OpenAI-compatible endpoint. Prints model id, reply, token usage and time.
# Exit 0 only for a nonempty reply. argv: <name> <api_base> <model> [reasoning_effort]
import json, sys, time, urllib.request
name, base, model = sys.argv[1:4]
extra = {"reasoning_effort": sys.argv[4]} if len(sys.argv) > 4 else {}
try:
    ids = [x.get("id") for x in json.load(urllib.request.urlopen(base + "/models", timeout=30)).get("data", [])]
except Exception as e:  # Ray Serve routes do not expose /models
    ids = "(no /models route: %s)" % getattr(e, "code", type(e).__name__)
body = {"model": model, "messages": [{"role": "user", "content": "Reply with exactly: fixture-ok"}], "max_tokens": 512, **extra}
t = time.time()
try:
    j = json.load(urllib.request.urlopen(urllib.request.Request(base + "/chat/completions", json.dumps(body).encode(),
                                                                {"Content-Type": "application/json"}), timeout=180))
except Exception as e:
    print("  %s: FAIL %s %s" % (name, type(e).__name__, str(e)[:120])); sys.exit(1)
c = (j["choices"][0]["message"].get("content") or "").strip(); u = j.get("usage", {})
print("  %s: %s model=%s /models=%s reply=%r tokens %s/%s %.2fs"
      % (name, "PASS" if c else "FAIL", j.get("model"), ids, c, u.get("prompt_tokens"), u.get("completion_tokens"), time.time() - t))
sys.exit(0 if c else 1)

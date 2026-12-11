#!/usr/bin/env python3
"""Docs tooling for the Splunk AI Tier docs site.

    python3 docs/_tools/docs.py generate          # fill <!-- BEGIN GENERATED: x --> blocks from _data/ai_tier.yml
    python3 docs/_tools/docs.py check             # links, anchors, nav front matter, generated blocks, banned patterns
    python3 docs/_tools/docs.py check --strict    # also fail on TODO / verify notes (run before publishing)
    python3 docs/_tools/docs.py preview OUT_DIR   # rough static HTML preview without Jekyll (for review only)

Requires Python 3.9+ and PyYAML. `preview` also needs the `markdown` package.
The real site is built by Jekyll + Just the Docs in .github/workflows/docs-site.yml.
"""
from __future__ import annotations

import html
import os
import re
import sys
from collections import defaultdict
from pathlib import Path

import yaml

DOCS = Path(__file__).resolve().parent.parent
DATA = DOCS / "_data" / "ai_tier.yml"
SITE_DIRS = ["get-started", "install", "connect", "operate", "troubleshoot", "reference", "develop"]

# Patterns that caused real customer confusion. They must never appear on the new site.
BANNED = [
    (re.compile(r"<branch-name>"), "Use the documented git ref from _data/ai_tier.yml, not a placeholder branch."),
    (re.compile(r"branch you were given", re.I), "Customers aren't 'given' a branch. Use the documented git ref."),
    (re.compile(r"/(blob|tree)/ai-tier-ga/"), "Don't link the ai-tier-ga branch. It is older than main and has diverged."),
    (re.compile(r"/(blob|tree)/release/v1\.0/"), "Link files on main (legacy) or a release tag, not a release branch."),
    (re.compile(r"\bAI tier\b"), "Write 'AI Tier' with a capital T."),
    (re.compile(r"\bthe engineering team's\b", re.I), "Customer docs: describe what the reader gets, not who wrote it."),
    (re.compile(r"being split into the pages", re.I), "Customer docs: don't narrate the docs migration."),
]

# Markers must start at column 0, so an indented example inside a code block is left alone.
GEN_RE = re.compile(r"^(<!-- BEGIN GENERATED: (?P<name>[\w-]+) -->\n)(?P<body>.*?)^(<!-- END GENERATED: (?P=name) -->)",
                    re.S | re.M)
LINK_RE = re.compile(r"(?<!\!)\[(?P<text>[^\]]+)\]\((?P<target>[^)\s]+)(?:\s+\"[^\"]*\")?\)")
HEADING_RE = re.compile(r"^(#{1,6})\s+(.*?)\s*#*\s*$")
FENCE_RE = re.compile(r"^\s*(```|~~~)")
# The one Liquid form pages may use: an asset path, e.g. ![Alt]({{ '/assets/diagrams/x.svg' | relative_url }})
ASSET_RE = re.compile(r"\{\{ '/(assets/[\w./-]+)' \| relative_url \}\}")


# ----------------------------------------------------------------------------- helpers

def site_pages() -> list[Path]:
    pages = [DOCS / "index.md"]
    for d in SITE_DIRS:
        pages += sorted((DOCS / d).rglob("*.md"))
    return [p for p in pages if p.exists()]


def split_front_matter(text: str) -> tuple[dict, str]:
    if text.startswith("---\n"):
        end = text.find("\n---\n", 4)
        if end != -1:
            return yaml.safe_load(text[4:end]) or {}, text[end + 5:]
    return {}, text


def strip_code(md: str, inline: bool = True) -> str:
    """Remove fenced code blocks (and inline code unless inline=False) so links/TODOs inside code are ignored."""
    out, in_fence = [], False
    for line in md.splitlines():
        if FENCE_RE.match(line):
            in_fence = not in_fence
            out.append("")
            continue
        out.append("" if in_fence else (re.sub(r"`[^`]*`", "", line) if inline else line))
    return "\n".join(out)


def slugify(text: str) -> str:
    """GitHub / kramdown-GFM style heading ids."""
    text = re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", text)      # [text](url) -> text
    text = re.sub(r"`([^`]*)`", r"\1", text)                     # code spans keep their text, underscores included
    text = re.sub(r"\*{1,3}(.+?)\*{1,3}", r"\1", text)             # *emphasis*
    text = re.sub(r"(?<!\w)_{1,3}(.+?)_{1,3}(?!\w)", r"\1", text)  # _emphasis_, not snake_case
    text = text.strip().lower()
    text = re.sub(r"[^\w\- ]", "", text)
    return text.replace(" ", "-")


def heading_ids(md: str) -> set[str]:
    ids, seen = set(), defaultdict(int)
    for line in strip_code(md, inline=False).splitlines():
        m = HEADING_RE.match(line)
        if not m:
            continue
        base = slugify(m.group(2))
        n = seen[base]
        seen[base] += 1
        ids.add(base if n == 0 else f"{base}-{n}")
    return ids


def load_data() -> dict:
    return yaml.safe_load(DATA.read_text())


# ----------------------------------------------------------------------------- generators

def _table(headers: list[str], rows: list[list[str]]) -> str:
    out = ["| " + " | ".join(headers) + " |", "|" + "|".join(["---"] * len(headers)) + "|"]
    out += ["| " + " | ".join(r) + " |" for r in rows]
    return "\n".join(out)


def _verify_block(notes: list[str]) -> str:
    notes = [n.strip() for n in notes if n]
    if not notes:
        return ""
    body = "\n".join(f"> - {n}" for n in notes)
    return "\n\n{: .todo }\n> **verify:** these values conflict across current sources.\n>\n" + body


def gen_release_banner(d):
    r = d["release"]
    return (f"{{: .note }}\nThese docs cover **Splunk AI Tier {r['version']}**, released "
            f"{r['date']}. See [Release notes](reference/release-notes.md) and the "
            f"[Compatibility matrix](reference/compatibility.md).")


def gen_release_line(d):
    r = d["release"]
    return f"Current release: **AI Tier {r['version']}**, released {r['date']}." + _verify_block([r.get("verify")])


def gen_clone(d):
    r = d["release"]
    return ("```bash\n"
            f"git clone -b {r['git_ref']} --single-branch {d['repo']}.git\n"
            "cd splunk-ai-operator/tools/ai-tier-cluster-setup\n"
            f"```\n\nUse this ref for AI Tier {r['version']}. Every command on this site assumes it.")


def gen_compat_splunk(d):
    rows = [[s["component"], s["k0s"], s["ai_pod"], s.get("note", "")] for s in d["splunk"]]
    return _table(["Component", "Bare metal or VMs (k0s)", "Cisco AI POD (OpenShift)", "Notes"], rows) + \
        _verify_block([s.get("verify") for s in d["splunk"]])


def gen_compat_platforms(d):
    rows = [[p["path"], p["kubernetes"], p["installer_os"], p["node_os"], p["status"]] for p in d["platforms"]]
    return _table(["Deployment path", "Kubernetes", "Installer host OS", "Node OS", "Status"], rows) + \
        _verify_block([p.get("verify") for p in d["platforms"]])


def gen_os_matrix(d):
    rows = [[o["mode"], o["installer"], o["nodes"], o["extra"]] for o in d["os_matrix"]]
    return _table(["Mode", "Installer host", "Cluster nodes", "Also needed"], rows)


def _hw(rows_in):
    rows = [[h["role"], h["count"], h["cpu"], h["ram"], h["disk"], h["details"]] for h in rows_in]
    return _table(["Node", "Count", "CPU", "Memory (RAM)", "Disk", "Node details"], rows)


def gen_hw_k0s(d):
    gpu = [[g["option"], g["workers"], g["gpus_per_worker"], g["vram"], g["total_gpus"], g["cpu"], g["ram"], g["disk"]]
           for g in d["gpu_options_k0s"]]
    return ("**Every cluster** has these nodes:\n\n" + _hw(d["hardware_k0s"]) +
            "\n\n**Plus GPU workers for one GPU option.** Choose **one** row. Don't mix GPU types in a cluster. "
            "CPU, memory, and disk are per GPU worker.\n\n" +
            _table(["GPU option", "GPU workers", "GPUs per worker", "GPU memory (VRAM) per GPU", "Total GPUs",
                    "CPU", "Memory (RAM)", "Disk"], gpu) +
            "\n\n" + d["smallest_k0s"].strip() + " A single model can't use GPUs on more than one node.")


def gen_smallest_k0s(d):
    return d["smallest_k0s"].strip()


def gen_installer_tools(d):
    t = d["installer_tools"]
    return f"""```bash
sudo dnf install -y ca-certificates curl git jq openssh-clients tar wget

# kubectl, matching the k0s version the installer uses
curl -fsSLO "https://dl.k8s.io/release/{t['kubectl']}/bin/linux/amd64/kubectl"
sudo install -o root -g root -m 0755 kubectl /usr/local/bin/kubectl && rm -f kubectl

# Helm 3
curl -fsSL https://raw.githubusercontent.com/helm/helm/main/scripts/get-helm-3 | bash

# yq
sudo curl -fsSL https://github.com/mikefarah/yq/releases/download/{t['yq']}/yq_linux_amd64 -o /usr/local/bin/yq
sudo chmod +x /usr/local/bin/yq

# crane (copies container images without a Docker daemon)
curl -fsSL https://github.com/google/go-containerregistry/releases/download/{t['crane']}/go-containerregistry_Linux_x86_64.tar.gz -o /tmp/crane.tar.gz
tar -xzf /tmp/crane.tar.gz -C /tmp crane
sudo install -o root -g root -m 0755 /tmp/crane /usr/local/bin/crane && rm -f /tmp/crane.tar.gz /tmp/crane
```

Check the tools:

```bash
kubectl version --client && helm version && git --version && jq --version && yq --version && crane version
```"""


def gen_hw_ai_pod(d):
    return _hw(d["hardware_ai_pod"]) + \
        ("\n\nThe reference AI POD configuration is a Cisco UCS C845A M8 with 2 × RTX PRO 6000 Blackwell GPUs. "
         "This is the minimum. To serve more requests, add GPUs and raise the scale factor. "
         "See [Scale AI Tier](operate/scale.md).")


def gen_gpus(d):
    rows = [[g["gpu"], g["k0s"], g["ai_pod"], g["setting"]] for g in d["gpus"]]
    return _table(["GPU", "Bare metal or VMs (k0s)", "Cisco AI POD (OpenShift)",
                   "`aiPlatform.defaultAcceleratorType`"], rows) + _verify_block([g.get("verify") for g in d["gpus"]])


def gen_ports(d):
    rows = [[p["port"], p["from"], p["to"], p["purpose"]] for p in d["ports"]]
    return _table(["Port", "From", "To", "Purpose"], rows) + _verify_block([d.get("ports_verify")])


def gen_storage(d):
    o = d["object_storage"]
    return f"- **Type:** {o['types']}\n- **Capacity:** {o['size']}"


def gen_install_time(d):
    t = d["install_time"]
    return f"- **First install:** {t['first_install']}.\n- **Repeat install:** {t['prestaged']}."


def gen_images(d):
    return _table([f"Image (AI Tier {d['release']['version']})"], [[f"`{i}`"] for i in d["images"]])


def gen_mirror_images(d):
    lines = ['REGISTRY="registry.example.com"   # your private registry', "for image in \\"]
    lines += [f"  {i} \\" for i in d["images"]]
    lines[-1] = lines[-1].rstrip(" \\") + "; do"
    lines += ['  crane copy "${image}" "${REGISTRY}/${image#docker.io/}"', "done"]
    return "```bash\n" + "\n".join(lines) + "\n```"


GENERATORS = {
    "release-banner": gen_release_banner,
    "release-line": gen_release_line,
    "clone": gen_clone,
    "compat-splunk": gen_compat_splunk,
    "compat-platforms": gen_compat_platforms,
    "os-matrix": gen_os_matrix,
    "hw-k0s": gen_hw_k0s,
    "smallest-k0s": gen_smallest_k0s,
    "installer-tools": gen_installer_tools,
    "hw-ai-pod": gen_hw_ai_pod,
    "gpus": gen_gpus,
    "ports": gen_ports,
    "storage": gen_storage,
    "install-time": gen_install_time,
    "images": gen_images,
    "mirror-images": gen_mirror_images,
}


def fix_relative(body: str, page: Path) -> str:
    """Generators write links relative to docs/; rewrite them relative to the page."""
    depth = len(page.relative_to(DOCS).parts) - 1
    if depth == 0:
        return body
    prefix = "../" * depth

    def rel(m):
        t = m.group("target")
        if re.match(r"^(https?:|mailto:|#)", t):
            return m.group(0)
        return f"[{m.group('text')}]({prefix}{t})"
    return LINK_RE.sub(rel, body)


def render_generated(text: str, page: Path, data: dict) -> tuple[str, list[str]]:
    errors = []

    def repl(m):
        name = m.group("name")
        if name not in GENERATORS:
            errors.append(f"unknown generated block '{name}'")
            return m.group(0)
        body = fix_relative(GENERATORS[name](data), page).strip("\n")
        # Blank lines around the content are required: kramdown (GitHub Pages) treats a table or list that
        # starts right after an HTML comment as plain text.
        return f"{m.group(1)}\n{body}\n\n{m.group(4)}"
    return GEN_RE.sub(repl, text), errors


# ----------------------------------------------------------------------------- commands

def cmd_generate() -> int:
    data, changed = load_data(), 0
    for p in site_pages():
        old = p.read_text()
        new, errs = render_generated(old, p, data)
        for e in errs:
            print(f"{p.relative_to(DOCS)}: {e}")
        if new != old:
            p.write_text(new)
            changed += 1
            print(f"updated {p.relative_to(DOCS)}")
    print(f"{changed} page(s) updated")
    return 0


def kramdown_pitfalls(body: str) -> list[str]:
    """Markdown that GitHub renders but kramdown (GitHub Pages) shows as plain text."""
    out, fence = [], None
    lines = body.split("\n")
    for i, line in enumerate(lines):
        prev = lines[i - 1] if i else ""
        if not fence and re.match(r"^\s*<!--.*-->\s*$", prev) and line.strip() and not line.lstrip().startswith("<!--"):
            out.append(f"line after an HTML comment needs a blank line before it: {line.strip()[:50]!r}")
        m = FENCE_RE.match(line)
        if m:
            fence = None if fence == m.group(1) else (fence or m.group(1))
            continue
        if fence:
            continue
        if re.match(r"^\s*[-*+] \[[ xX]\] ", line):
            out.append(f"task list items render as literal '[ ]' text: {line.strip()[:50]!r}")
        for m in ASSET_RE.finditer(line):
            if not (DOCS / m.group(1)).is_file():
                out.append(f"missing asset {m.group(1)}")
        if re.search(r"\{\{|\{%", ASSET_RE.sub("", line)):
            out.append(f"Liquid tags outside code break the Jekyll build: {line.strip()[:50]!r}")
        if re.match(r"^\s*!\[[^\]]*\]\((?!\{\{)", line):
            out.append("embed images with {{ '/assets/...' | relative_url }} so they work at every page depth")
    return out


def cmd_check(strict: bool) -> int:
    data = load_data()
    pages = site_pages()
    problems, todos, externals = [], [], set()
    fm_by_page, ids_by_page = {}, {}

    for p in pages:
        text = p.read_text()
        fm, body = split_front_matter(text)
        fm_by_page[p] = fm
        ids_by_page[p] = heading_ids(body)

    titles = {fm.get("title"): p for p, fm in fm_by_page.items()}
    orders = defaultdict(list)

    for p in pages:
        rel = p.relative_to(DOCS)
        text = p.read_text()
        fm, body = fm_by_page[p], split_front_matter(text)[1]

        # front matter / navigation
        if not fm.get("title"):
            problems.append(f"{rel}: missing title in front matter")
        if "nav_order" not in fm and not fm.get("nav_exclude"):
            problems.append(f"{rel}: missing nav_order")
        parent = fm.get("parent")
        if parent:
            pp = titles.get(parent)
            if not pp:
                problems.append(f"{rel}: parent '{parent}' does not match any page title")
            elif not fm_by_page[pp].get("has_children"):
                problems.append(f"{rel}: parent '{parent}' lacks has_children: true")
            if fm.get("grand_parent") and pp and fm_by_page[pp].get("parent") != fm.get("grand_parent"):
                problems.append(f"{rel}: grand_parent mismatch")
        if p.name == "index.md" and p.parent != DOCS and not fm.get("has_children"):
            problems.append(f"{rel}: section index should set has_children: true")
        orders[(parent, fm.get("grand_parent"))].append((fm.get("nav_order"), rel))

        # constructs kramdown renders differently from GitHub
        problems += [f"{rel}: {e}" for e in kramdown_pitfalls(body)]

        # generated blocks are current
        regen, errs = render_generated(text, p, data)
        problems += [f"{rel}: {e}" for e in errs]
        if regen != text:
            problems.append(f"{rel}: generated block out of date (run docs.py generate)")

        prose = strip_code(body)

        # banned patterns (anywhere, including code)
        for rx, why in BANNED:
            if rx.search(body):
                problems.append(f"{rel}: banned pattern {rx.pattern!r}: {why}")

        # TODOs (prose only, so docs about the convention itself don't count)
        for i, line in enumerate(prose.splitlines(), 1):
            if "TODO(" in line or ".todo }" in line:
                todos.append(f"{rel}:{i}: {line.strip()[:110]}")

        # links
        for m in LINK_RE.finditer(prose):
            target = m.group("target")
            if target.startswith(("http://", "https://")):
                externals.add(target)
                continue
            if target.startswith("mailto:"):
                continue
            path_part, _, frag = target.partition("#")
            if not path_part:
                dest = p
            else:
                dest = (p.parent / path_part).resolve()
                if dest.is_dir():
                    dest = dest / "index.md"
                if dest.suffix != ".md":
                    problems.append(f"{rel}: internal link should point to a .md file: {target}")
                    continue
                if not dest.exists():
                    problems.append(f"{rel}: broken link {target}")
                    continue
                if dest not in ids_by_page:
                    problems.append(f"{rel}: link leaves the site (legacy or excluded file): {target}")
                    continue
            if frag and frag not in ids_by_page.get(dest, set()):
                problems.append(f"{rel}: missing anchor #{frag} in {dest.relative_to(DOCS)}")

    for (parent, _), items in orders.items():
        seen = defaultdict(list)
        for order, rel in items:
            seen[order].append(str(rel))
        for order, rels in seen.items():
            if len(rels) > 1:
                problems.append(f"duplicate nav_order {order} under '{parent or 'top level'}': {', '.join(rels)}")

    # every page reachable: top-level pages or children of a real parent
    print(f"Checked {len(pages)} pages, {len(externals)} distinct external links.")
    repo_links = sorted(u for u in externals if "github.com/splunk/splunk-ai-operator" in u)
    print(f"  {len(repo_links)} links into the repo (legacy guides and source files).")
    if todos:
        print(f"  {len(todos)} TODO / verify markers remain" + (" (strict: failing)" if strict else ""))
        for t in todos:
            print("    " + t)
    for pr in problems:
        print("ERROR " + pr)
    failed = bool(problems) or (strict and bool(todos))
    print("FAILED" if failed else "OK")
    return 1 if failed else 0


# ----------------------------------------------------------------------------- preview (review aid only)

PREVIEW_CSS = """
:root{--fg:#1f2328;--muted:#5c6773;--bg:#fff;--side:#f5f6fa;--accent:#7253ed;--border:#e1e4e8;
--note:#2869e6;--tip:#027a48;--important:#b07d00;--warning:#d1242f;--todo:#7253ed}
*{box-sizing:border-box}body{margin:0;font:16px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;color:var(--fg);background:var(--bg)}
.wrap{display:flex;min-height:100vh}aside{width:270px;flex:none;background:var(--side);border-right:1px solid var(--border);padding:16px 12px;position:sticky;top:0;height:100vh;overflow:auto}
aside .brand{font-weight:600;font-size:18px;margin:4px 8px 14px;display:block;color:var(--fg);text-decoration:none}
aside ul{list-style:none;margin:0;padding:0}aside li a{display:block;padding:4px 8px;border-radius:4px;color:var(--fg);text-decoration:none;font-size:14px}
aside li a:hover{background:#e8e9f3}aside li a.active{background:#e6e0fd;color:#4b2fc4;font-weight:600}aside ul ul{padding-left:12px;border-left:1px solid var(--border);margin-left:8px}
main{flex:1;max-width:900px;padding:24px 40px 80px}.topbar{display:flex;gap:16px;justify-content:flex-end;font-size:13px;margin-bottom:8px}
.crumbs{font-size:13px;color:var(--muted);margin-bottom:8px}.crumbs a{color:var(--muted)}a{color:var(--accent)}
h1{font-size:2rem;margin:.2em 0 .5em}h2{margin-top:1.8em;border-bottom:1px solid var(--border);padding-bottom:.2em}h3{margin-top:1.4em}
table{border-collapse:collapse;width:100%;font-size:14px;margin:12px 0;display:block;overflow-x:auto}th,td{border:1px solid var(--border);padding:6px 10px;text-align:left;vertical-align:top}th{background:#f6f8fa}
code{background:#f3f4f6;padding:.1em .3em;border-radius:4px;font-size:.9em}pre{background:#f6f8fa;padding:12px;border-radius:6px;overflow:auto;border:1px solid var(--border)}pre code{background:none;padding:0}
.callout{border-left:4px solid var(--note);background:#f1f6ff;padding:8px 14px;margin:14px 0;border-radius:0 6px 6px 0}.callout>p:first-child::before{font-weight:700;display:block;font-size:12px;text-transform:uppercase;letter-spacing:.04em;margin-bottom:2px}
.callout-note>p:first-child::before{content:"Note"}.callout-tip{border-color:var(--tip);background:#ecfdf3}.callout-tip>p:first-child::before{content:"Tip"}
.callout-important{border-color:var(--important);background:#fff8e1}.callout-important>p:first-child::before{content:"Important"}
.callout-warning{border-color:var(--warning);background:#fff1f0}.callout-warning>p:first-child::before{content:"Warning"}
.callout-todo{border-color:var(--todo);background:#f4f0ff}.callout-todo>p:first-child::before{content:"Draft: verify before publishing"}
.callout blockquote{margin:0;padding:0;border:0}.children{margin-top:2em;border-top:1px solid var(--border);padding-top:1em}.children h2{border:0}
.footer{margin-top:48px;font-size:13px;color:var(--muted);border-top:1px solid var(--border);padding-top:12px}.draft{background:#7253ed;color:#fff;font-size:12px;padding:4px 10px;text-align:center}
@media (max-width:800px){.wrap{display:block}aside{position:static;width:auto;height:auto}main{padding:16px}}
"""


def render_mermaid(src: str) -> str:
    """Inline SVG via the Mermaid CLI when it's installed, so the preview works offline."""
    import shutil
    import subprocess
    import tempfile
    if shutil.which("mmdc"):
        with tempfile.TemporaryDirectory() as td:
            i, o = Path(td, "d.mmd"), Path(td, "d.svg")
            i.write_text(src)
            r = subprocess.run(["mmdc", "-i", str(i), "-o", str(o), "-b", "transparent"], capture_output=True)
            if r.returncode == 0 and o.exists():
                svg = o.read_text()
                svg = re.sub(r"^<\?xml[^>]*>", "", svg)
                return f'<div class="diagram" style="overflow-x:auto;margin:16px 0">{svg}</div>'
    return f'<pre class="mermaid">{html.escape(src)}</pre>'


def cmd_preview(out_dir: str) -> int:
    import markdown  # type: ignore

    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    pages = site_pages()
    meta = {}
    for p in pages:
        fm, body = split_front_matter(p.read_text())
        meta[p] = (fm, body)
    by_title = {fm.get("title"): p for p, (fm, _) in meta.items()}

    def kids(parent_title):
        k = [p for p, (fm, _) in meta.items() if fm.get("parent") == parent_title]
        return sorted(k, key=lambda q: meta[q][0].get("nav_order", 99))

    top = sorted([p for p, (fm, _) in meta.items() if not fm.get("parent")], key=lambda q: meta[q][0].get("nav_order", 99))

    def out_path(p: Path) -> Path:
        return out / p.relative_to(DOCS).with_suffix(".html")

    def href(frm: Path, to: Path) -> str:
        return os.path.relpath(out_path(to), out_path(frm).parent)

    def nav_html(cur: Path) -> str:
        def item(p):
            fm = meta[p][0]
            cls = ' class="active"' if p == cur else ""
            sub = ""
            if fm.get("has_children"):
                ch = kids(fm.get("title"))
                if ch:
                    sub = "<ul>" + "".join(item(c) for c in ch) + "</ul>"
            return f'<li><a{cls} href="{href(cur, p)}">{html.escape(fm.get("title", p.stem))}</a>{sub}</li>'
        return "<ul>" + "".join(item(p) for p in top) + "</ul>"

    def callouts(md: str) -> str:
        lines, res, i = md.splitlines(), [], 0
        while i < len(lines):
            m = re.match(r"^\{:\s*\.([\w-]+)\s*\}\s*$", lines[i])
            if m:
                kind = m.group(1).replace("-title", "")
                i += 1
                block = []
                while i < len(lines) and lines[i].strip() != "":
                    block.append(re.sub(r"^>\s?", "", lines[i]))
                    i += 1
                res.append(f'<div class="callout callout-{kind}" markdown="1">\n\n' + "\n".join(block) + "\n\n</div>")
                continue
            res.append(lines[i])
            i += 1
        return "\n".join(res)

    md = markdown.Markdown(extensions=["tables", "fenced_code", "md_in_html", "toc", "sane_lists", "def_list"],
                           extension_configs={"toc": {"slugify": lambda v, s: slugify(v)}})
    for p in pages:
        fm, body = meta[p]
        md.reset()
        content = md.convert(callouts(body))

        def fix(m):
            t = m.group(1)
            if t.startswith(("http", "#", "mailto:")):
                return m.group(0)
            path, _, frag = t.partition("#")
            if path.endswith(".md"):
                dest = (p.parent / path).resolve()
                if dest.exists():
                    return f'href="{href(p, dest)}' + (f"#{frag}" if frag else "") + '"'
            return m.group(0)
        content = re.sub(r'href="([^"]+)"', fix, content)
        content = re.sub(r'<pre><code class="language-mermaid">(.*?)</code></pre>',
                         lambda m: render_mermaid(html.unescape(m.group(1))), content, flags=re.S)
        crumbs = []
        par = fm.get("parent")
        if par and par in by_title:
            gp = meta[by_title[par]][0].get("parent")
            if gp and gp in by_title:
                crumbs.append(f'<a href="{href(p, by_title[gp])}">{html.escape(gp)}</a>')
            crumbs.append(f'<a href="{href(p, by_title[par])}">{html.escape(par)}</a>')
        children = ""
        if fm.get("has_children"):
            ch = kids(fm.get("title"))
            if ch:
                children = '<div class="children"><h2>In this section</h2><ul>' + "".join(
                    f'<li><a href="{href(p, c)}">{html.escape(meta[c][0]["title"])}</a>'
                    f'{" — " + html.escape(meta[c][0].get("description", "")) if meta[c][0].get("description") else ""}</li>'
                    for c in ch) + "</ul></div>"
        edit = f"https://github.com/splunk/splunk-ai-operator/edit/main/docs/{p.relative_to(DOCS).as_posix()}"
        page = f"""<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{html.escape(fm.get('title',''))} | Splunk AI Tier</title><style>{PREVIEW_CSS}</style>
<script type="module">import mermaid from 'https://cdn.jsdelivr.net/npm/mermaid@10.9.1/dist/mermaid.esm.min.mjs';mermaid.initialize({{startOnLoad:true}});</script></head>
<body><div class="draft">DRAFT PREVIEW. Not published. Rendered without Jekyll, so it only approximates Just the Docs.</div><div class="wrap"><aside><a class="brand" href="{href(p, DOCS / 'index.md')}">Splunk AI Tier</a>{nav_html(p)}</aside>
<main><div class="topbar"><a href="https://github.com/splunk/splunk-ai-operator">GitHub repository</a><a href="https://splunkbase.splunk.com/app/9666">AI Tier on Splunkbase</a></div>
<div class="crumbs">{' / '.join(crumbs)}</div>{content}{children}
<div class="footer"><a href="{edit}">Edit this page on GitHub</a> · Copyright © Splunk, a Cisco company.</div></main></div></body></html>"""
        dest = out_path(p)
        dest.parent.mkdir(parents=True, exist_ok=True)
        dest.write_text(page)
    print(f"Preview written to {out} ({len(pages)} pages). Open {out / 'index.html'}")
    return 0


def main(argv: list[str]) -> int:
    if len(argv) < 2 or argv[1] not in ("generate", "check", "preview"):
        print(__doc__)
        return 2
    if argv[1] == "generate":
        return cmd_generate()
    if argv[1] == "check":
        return cmd_check(strict="--strict" in argv)
    if len(argv) < 3:
        print("usage: docs.py preview OUT_DIR")
        return 2
    return cmd_preview(argv[2])


if __name__ == "__main__":
    sys.exit(main(sys.argv))

#!/usr/bin/env python3
"""Draw the docs site's diagrams as SVG files in docs/assets/diagrams/.

    python3 docs/_tools/diagrams.py

The diagrams show what a customer sets up and connects, not the services inside AI Tier.
Change a diagram here, run the script, and commit the script and the SVG together.
Pages embed them with:  ![Alt text]({{ '/assets/diagrams/NAME.svg' | relative_url }})
"""
from pathlib import Path
from xml.sax.saxutils import escape

OUT = Path(__file__).resolve().parent.parent / "assets" / "diagrams"

FONT = "-apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif"
INK, MUTED, LINE = "#1f2430", "#5c6372", "#c7ccd6"
ZONE_FILL, ZONE_LINE = "#f5f6f8", "#cfd4dc"
ACCENT, ACCENT_FILL, ACCENT_SOFT = "#5e41d0", "#f3f0fd", "#e6e0fb"
ARROW = "#4a5160"


class Svg:
    def __init__(self, w, h, title, desc):
        self.w, self.h, self.items = w, h, []
        self.title, self.desc = title, desc
        self.halo = "#ffffff"   # label background; diagrams drawn on a zone use the zone color

    def add(self, s):
        self.items.append(s)

    def text(self, x, y, s, size=13, weight=400, color=INK, anchor="start", halo=None):
        h = (f' stroke="{halo}" stroke-width="5" stroke-linejoin="round" paint-order="stroke"' if halo else "")
        self.add(f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{weight}" fill="{color}" '
                 f'text-anchor="{anchor}"{h}>{escape(s)}</text>')

    def lines(self, x, y, rows, size=13, weight=400, color=INK, anchor="middle", gap=None, halo=None):
        gap = gap or round(size * 1.35)
        for i, r in enumerate(rows):
            self.text(x, y + i * gap, r, size, weight, color, anchor, halo)

    def box(self, x, y, w, h, fill="#ffffff", stroke=LINE, r=10, dash=None, sw=1.25):
        d = f' stroke-dasharray="{dash}"' if dash else ""
        self.add(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="{r}" fill="{fill}" stroke="{stroke}" '
                 f'stroke-width="{sw}"{d}/>')

    def card(self, x, y, w, h, title, sub=None, accent=False, muted=False):
        fill, stroke = (ACCENT_FILL, ACCENT) if accent else ("#ffffff", LINE)
        if muted:
            fill, stroke = "#fafafa", LINE
        self.box(x, y, w, h, fill, stroke, sw=1.6 if accent else 1.25)
        cx = x + w / 2
        if sub:
            self.text(cx, y + h / 2 - 3, title, 14, 600, MUTED if muted else INK, "middle")
            self.text(cx, y + h / 2 + 15, sub, 12, 400, MUTED, "middle")
        else:
            self.text(cx, y + h / 2 + 5, title, 14, 600, MUTED if muted else INK, "middle")

    def chip(self, x, y, w, h, label, strong=False):
        self.box(x, y, w, h, "#ffffff" if not strong else ACCENT_SOFT, ACCENT if strong else LINE, r=h / 2)
        self.text(x + w / 2, y + h / 2 + 4.5, label, 12.5, 600 if strong else 500, INK, "middle")

    def arrow(self, pts, label=None, lx=None, ly=None, dashed=False, both=False, anchor="middle", lsize=12,
              halo=None):
        d = "M" + " L".join(f"{a},{b}" for a, b in pts)
        dash = ' stroke-dasharray="5 4"' if dashed else ""
        start = ' marker-start="url(#tail)"' if both else ""
        self.add(f'<path d="{d}" fill="none" stroke="{ARROW}" stroke-width="1.5"{dash} '
                 f'marker-end="url(#head)"{start}/>')
        if label:
            rows = label if isinstance(label, list) else [label]
            self.lines(lx, ly, rows, lsize, 500, MUTED, anchor, halo=halo or self.halo)

    def cylinder(self, x, y, w, h, rows):
        e = 9
        self.add(f'<path d="M{x},{y+e} a{w/2},{e} 0 0,0 {w},0 v{h-2*e} a{w/2},{e} 0 0,1 -{w},0 z" '
                 f'fill="#ffffff" stroke="{LINE}" stroke-width="1.25"/>')
        self.add(f'<ellipse cx="{x+w/2}" cy="{y+e}" rx="{w/2}" ry="{e}" fill="#ffffff" stroke="{LINE}" '
                 f'stroke-width="1.25"/>')
        self.text(x + w / 2, y + h / 2 + 4, rows[0], 14, 600, INK, "middle")
        if len(rows) > 1:
            self.lines(x + w / 2, y + h / 2 + 22, rows[1:], 12, 400, MUTED)

    def zone(self, x, y, w, h, label):
        self.halo = ZONE_FILL
        self.box(x, y, w, h, ZONE_FILL, ZONE_LINE, r=14, dash="6 5")
        self.text(x + 16, y + 24, label, 12, 700, MUTED)

    def lock(self, x, y):
        self.add(f'<g transform="translate({x},{y})" fill="none" stroke="{ACCENT}" stroke-width="1.6">'
                 f'<rect x="0" y="6" width="12" height="9" rx="2" fill="{ACCENT_SOFT}"/>'
                 f'<path d="M2.5,6 v-2 a3.5,3.5 0 0,1 7,0 v2"/></g>')

    def save(self, name):
        defs = (f'<defs><marker id="head" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" '
                f'orient="auto-start-reverse"><path d="M0,1 L9,5 L0,9 z" fill="{ARROW}"/></marker>'
                f'<marker id="tail" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" '
                f'orient="auto-start-reverse"><path d="M0,1 L9,5 L0,9 z" fill="{ARROW}"/></marker></defs>')
        svg = (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {self.w} {self.h}" width="{self.w}" '
               f'height="{self.h}" role="img" aria-labelledby="t d" font-family="{FONT}">\n'
               f'<title id="t">{escape(self.title)}</title>\n<desc id="d">{escape(self.desc)}</desc>\n'
               f'{defs}\n<rect width="100%" height="100%" fill="#ffffff"/>\n' + "\n".join(self.items) + "\n</svg>\n")
        OUT.mkdir(parents=True, exist_ok=True)
        (OUT / f"{name}.svg").write_text(svg)
        print(f"wrote {(OUT / f'{name}.svg').relative_to(OUT.parent.parent)}")


def overview():
    s = Svg(900, 400, "How AI Tier fits in your environment",
            "Analysts use Splunk Web. The Splunk Enterprise search head, with the Splunk AI Assistant and AI Toolkit "
            "apps, sends AI requests over HTTPS with a Splunk-signed token to AI Tier, which runs on your GPU servers "
            "or a Cisco AI POD. AI Tier checks each token with Splunk and keeps model weights in your object storage. "
            "Prompts and answers stay inside your environment.")
    s.zone(20, 20, 860, 360, "YOUR ENVIRONMENT")
    s.card(50, 60, 210, 60, "Analysts", "Splunk Web in a browser")
    s.box(50, 180, 210, 130)
    s.text(155, 208, "Splunk Enterprise", 14, 600, INK, "middle")
    s.text(155, 226, "search head", 12, 400, MUTED, "middle")
    s.chip(68, 240, 174, 26, "Splunk AI Assistant")
    s.chip(68, 274, 174, 26, "AI Toolkit")
    s.arrow([(155, 120), (155, 178)], "Splunk Web", 165, 154, anchor="start")
    # AI Tier
    s.box(440, 60, 250, 260, ACCENT_FILL, ACCENT, r=12, sw=1.6)
    s.text(565, 90, "AI Tier", 16, 700, INK, "middle")
    s.text(565, 109, "On your GPU servers or a Cisco AI POD", 12, 400, MUTED, "middle")
    s.chip(462, 126, 206, 32, "AI Assistant endpoint", strong=True)
    s.chip(462, 168, 206, 32, "AI Toolkit endpoint", strong=True)
    s.box(462, 222, 206, 76, "#ffffff", LINE, r=10)
    s.text(565, 252, "Hosted models", 14, 600, INK, "middle")
    s.text(565, 271, "Run on your GPUs", 12, 400, MUTED, "middle")
    s.arrow([(262, 90), (438, 90)], "HTTPS", 350, 82)
    s.arrow([(262, 222), (438, 222)], ["AI requests over HTTPS,", "with a Splunk-signed token"], 350, 196)
    s.arrow([(438, 276), (262, 276)], ["AI Tier checks each token", "with Splunk (port 8089)"], 350, 296, dashed=True)
    # storage
    s.cylinder(740, 140, 120, 110, ["Object storage", "Model weights", "and data"])
    s.arrow([(692, 195), (738, 195)])
    # footer
    s.lock(50, 337)
    s.text(70, 350, "Prompts and answers stay inside your environment, unless you connect your own LLM hosted "
                    "elsewhere.", 12.5, 500, MUTED)
    s.save("overview")


def load_balancer():
    s = Svg(900, 230, "Load balancer in front of AI Tier",
            "Analysts' browsers and the Splunk search head connect over HTTPS, usually on port 443, to your load "
            "balancer, which terminates TLS. The load balancer forwards plain HTTP to the AI Tier worker nodes on "
            "NodePort 30080 for the AI Assistant endpoint and 30081 for the AI Toolkit endpoint.")
    s.card(30, 36, 200, 58, "Analysts' browsers")
    s.card(30, 136, 200, 58, "Splunk search head")
    s.box(350, 66, 200, 98, "#ffffff", INK, r=10, sw=1.5)
    s.text(450, 106, "Your load balancer", 14, 600, INK, "middle")
    s.text(450, 125, "Terminates TLS", 12, 400, MUTED, "middle")
    s.arrow([(232, 65), (290, 65), (290, 100), (348, 100)])
    s.arrow([(232, 165), (290, 165), (290, 130), (348, 130)])
    s.text(290, 50, "HTTPS (443)", 12, 500, MUTED, "middle")
    s.text(290, 188, "HTTPS (443)", 12, 500, MUTED, "middle")
    s.box(670, 30, 200, 170, ACCENT_FILL, ACCENT, r=12, sw=1.6)
    s.text(770, 60, "AI Tier worker nodes", 14, 700, INK, "middle")
    s.chip(688, 82, 164, 30, "30080 · AI Assistant", strong=True)
    s.chip(688, 124, 164, 30, "30081 · AI Toolkit", strong=True)
    s.text(770, 182, "NodePorts, plain HTTP", 12, 400, MUTED, "middle")
    s.arrow([(552, 115), (668, 115)], "HTTP", 610, 106)
    s.save("load-balancer")


def air_gapped():
    s = Svg(900, 330, "How an air-gapped install works",
            "An installer host inside your network downloads images, packages, and model weights from the internet. "
            "It pushes images to your private registry, uploads models to your object storage, and installs over "
            "SSH on the cluster nodes, which have no internet access. The nodes pull images and models from your "
            "registry and storage.")
    s.zone(20, 20, 150, 290, "INTERNET")
    s.lines(95, 140, ["Hugging Face", "Docker Hub", "Package", "repositories"], 12.5, 500, MUTED, gap=17)
    s.zone(200, 20, 680, 290, "YOUR NETWORK")
    s.box(240, 115, 170, 90, "#ffffff", INK, r=10, sw=1.5)
    s.text(325, 152, "Installer host", 14, 600, INK, "middle")
    s.lines(325, 172, ["Reaches the internet", "and the nodes over SSH"], 11.5, 400, MUTED, gap=15)
    s.arrow([(172, 160), (238, 160)], "Download", 205, 151)
    s.card(570, 46, 180, 56, "Private registry", "Container images")
    s.card(570, 132, 180, 56, "Object storage", "Model weights")
    s.box(570, 218, 180, 66, ACCENT_FILL, ACCENT, r=12, sw=1.6)
    s.text(660, 247, "Cluster nodes", 14, 700, INK, "middle")
    s.text(660, 266, "No internet access", 12, 400, MUTED, "middle")
    s.arrow([(412, 140), (440, 140), (440, 74), (568, 74)], "Push images", 452, 66, anchor="start")
    s.arrow([(412, 160), (568, 160)], "Upload models", 452, 152, anchor="start")
    s.arrow([(412, 180), (440, 180), (440, 251), (568, 251)], "Install over SSH", 452, 243, anchor="start")
    s.add(f'<path d="M752,74 H800 V160 M752,160 H800" fill="none" stroke="{ARROW}" stroke-width="1.5"/>')
    s.arrow([(800, 160), (800, 251), (752, 251)])
    s.lines(810, 190, ["Nodes pull", "images", "and models"], 12, 500, MUTED, anchor="start", gap=15)
    s.save("air-gapped")


def choose_path():
    s = Svg(900, 440, "Choose your deployment path",
            "Can you send AI requests to Splunk Cloud? If yes, consider Cloud Connected. If not, do you have a Cisco "
            "AI POD for Splunk? If yes, install on Cisco AI POD. If not, do you want to use an existing Kubernetes "
            "cluster? If yes, see Other Kubernetes platforms, which aren't qualified. If not, can the cluster nodes "
            "reach the internet? If yes, install on bare metal or VMs, internet connected. If not, install on bare metal or "
            "VMs, air-gapped.")
    qs = ["Can you send AI requests to Splunk Cloud?",
          "Do you have a Cisco AI POD for Splunk?",
          "Do you want to use an existing Kubernetes cluster?",
          "Can the cluster nodes reach the internet?"]
    outs = [("Consider Cloud Connected", "help.splunk.com", "neutral"),
            ("Install on Cisco AI POD", "Internet connected or air-gapped", "accent"),
            ("Other Kubernetes platforms", "Not qualified in this release", "muted"),
            ("Bare metal or VMs, internet connected", "k0s, installed for you", "accent")]
    qx, qw, qh, ox, ow, oh = 30, 400, 52, 560, 310, 52
    for i, q in enumerate(qs):
        y = 24 + i * 86
        s.box(qx, y, qw, qh, "#ffffff", INK, r=26, sw=1.4)
        s.text(qx + qw / 2, y + qh / 2 + 5, q, 14, 600, INK, "middle")
        t, sub, kind = outs[i]
        s.card(ox, y, ow, oh, t, sub, accent=kind == "accent", muted=kind == "muted")
        s.arrow([(qx + qw + 2, y + qh / 2), (ox - 2, y + qh / 2)], "Yes", (qx + qw + ox) / 2, y + qh / 2 - 8)
        if i < len(qs) - 1:
            s.arrow([(qx + qw / 2, y + qh + 2), (qx + qw / 2, y + 86 - 2)], "No", qx + qw / 2 + 10, y + qh + 21,
                    anchor="start")
    y4 = 24 + 3 * 86
    s.card(ox, y4 + 86, ow, oh, "Bare metal or VMs, air-gapped", "k0s, staged from an installer host", accent=True)
    s.arrow([(qx + qw / 2, y4 + qh + 2), (qx + qw / 2, y4 + 86 + oh / 2), (ox - 2, y4 + 86 + oh / 2)],
            "No", qx + qw / 2 + 10, y4 + qh + 21, anchor="start")
    s.save("choose-your-path")


if __name__ == "__main__":
    overview()
    load_balancer()
    air_gapped()
    choose_path()

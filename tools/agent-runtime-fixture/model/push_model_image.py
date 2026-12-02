#!/usr/bin/env python3
"""Packages a verified model file as a single-layer OCI image and pushes it to a registry.

The image is the file alone at the image root (a "FROM scratch" image), meant to be mounted
read-only as a Kubernetes image volume. The layer is an uncompressed, reproducible tar (fixed
owner, mode and mtime), so the same file always gives the same layer digest.

Usage:
  push_model_image.py --file PATH --sha256 HEX --registry HOST --repository REPO --tag TAG
                      [--label key=value ...]
Reads the registry password from stdin (for ECR: `aws ecr get-login-password`, user AWS). The
password is kept in memory only and never printed. Prints the pushed manifest digest.
Needs only the Python standard library.
"""
import argparse
import base64
import hashlib
import io
import json
import os
import sys
import tarfile
import tempfile
import urllib.error
import urllib.parse
import urllib.request

CHUNK = 64 * 1024 * 1024


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for b in iter(lambda: f.read(8 * 1024 * 1024), b""):
            h.update(b)
    return h.hexdigest()


def build_layer(src, name, out_dir):
    """Writes a reproducible tar holding src as /name; returns (path, sha256, size)."""
    path = os.path.join(out_dir, "layer.tar")
    with tarfile.open(path, "w", format=tarfile.PAX_FORMAT) as tar:
        info = tarfile.TarInfo(name)
        info.size = os.path.getsize(src)
        info.mode, info.uid, info.gid, info.mtime = 0o644, 0, 0, 0
        info.uname = info.gname = ""
        with open(src, "rb") as f:
            tar.addfile(info, f)
    return path, sha256_file(path), os.path.getsize(path)


class Registry:
    def __init__(self, host, repo, user, password, scheme="https"):
        self.base = f"{scheme}://{host}"
        self.repo = repo
        self.auth = "Basic " + base64.b64encode(f"{user}:{password}".encode()).decode()

    def call(self, method, url, data=None, headers=None, ok=(200, 201, 202, 204)):
        if not url.startswith("http"):
            url = self.base + url
        h = {"Authorization": self.auth}
        h.update(headers or {})
        req = urllib.request.Request(url, data=data, headers=h, method=method)
        try:
            r = urllib.request.urlopen(req, timeout=600)
        except urllib.error.HTTPError as e:
            if e.code in ok:
                return e
            body = e.read()[:300].decode(errors="replace")
            raise SystemExit(f"registry {method} {urllib.parse.urlparse(url).path}: HTTP {e.code} {body}")
        if r.status not in ok:
            raise SystemExit(f"registry {method} {urllib.parse.urlparse(url).path}: HTTP {r.status}")
        return r

    def location(self, r):
        loc = r.headers["Location"]
        return loc if loc.startswith("http") else self.base + loc

    def has_blob(self, digest):
        r = self.call("HEAD", f"/v2/{self.repo}/blobs/{digest}", ok=(200, 404))
        return getattr(r, "status", getattr(r, "code", 0)) == 200

    def push_blob(self, digest, path=None, data=None):
        if self.has_blob(digest):
            print(f"blob {digest[:19]}... already present")
            return
        loc = self.location(self.call("POST", f"/v2/{self.repo}/blobs/uploads/"))
        size = os.path.getsize(path) if path else len(data)
        src = open(path, "rb") if path else io.BytesIO(data)
        with src:
            off = 0
            while off < size:
                chunk = src.read(CHUNK)
                end = off + len(chunk) - 1
                r = self.call("PATCH", loc, data=chunk, headers={
                    "Content-Type": "application/octet-stream",
                    "Content-Range": f"{off}-{end}", "Content-Length": str(len(chunk))})
                loc = self.location(r)
                off = end + 1
                if path:
                    print(f"  uploaded {off * 100 // size}%", flush=True)
        sep = "&" if "?" in loc else "?"
        self.call("PUT", f"{loc}{sep}digest={urllib.parse.quote(digest)}", data=b"",
                  headers={"Content-Length": "0"})
        print(f"blob {digest[:19]}... pushed ({size} bytes)")

    def put_manifest(self, tag, manifest):
        body = json.dumps(manifest, separators=(",", ":")).encode()
        self.call("PUT", f"/v2/{self.repo}/manifests/{tag}", data=body,
                  headers={"Content-Type": manifest["mediaType"]})
        return "sha256:" + hashlib.sha256(body).hexdigest()


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--file", required=True)
    ap.add_argument("--sha256", required=True)
    ap.add_argument("--registry", required=True)
    ap.add_argument("--repository", required=True)
    ap.add_argument("--tag", required=True)
    ap.add_argument("--user", default="AWS")
    ap.add_argument("--label", action="append", default=[])
    ap.add_argument("--plain-http", action="store_true", help="for a local test registry only")
    a = ap.parse_args()
    password = sys.stdin.readline().strip()
    if not password:
        raise SystemExit("no registry password on stdin")

    got = sha256_file(a.file)
    if got != a.sha256:
        raise SystemExit(f"model sha256 mismatch: got {got}, want {a.sha256}")
    print(f"model file verified: sha256 {got}")

    name = os.path.basename(a.file)
    with tempfile.TemporaryDirectory(dir=os.path.dirname(os.path.abspath(a.file))) as tmp:
        layer, layer_sha, layer_size = build_layer(a.file, name, tmp)
        layer_digest = "sha256:" + layer_sha
        print(f"layer {layer_digest} ({layer_size} bytes)")
        labels = dict(kv.split("=", 1) for kv in a.label)
        config = {"architecture": "amd64", "os": "linux", "config": {"Labels": labels},
                  "rootfs": {"type": "layers", "diff_ids": [layer_digest]},
                  "history": [{"created_by": f"COPY {name} /{name}"}]}
        cbytes = json.dumps(config, separators=(",", ":"), sort_keys=True).encode()
        cdigest = "sha256:" + hashlib.sha256(cbytes).hexdigest()
        reg = Registry(a.registry, a.repository, a.user, password, "http" if a.plain_http else "https")
        reg.push_blob(layer_digest, path=layer)
        reg.push_blob(cdigest, data=cbytes)
        manifest = {"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
                    "config": {"mediaType": "application/vnd.oci.image.config.v1+json",
                               "digest": cdigest, "size": len(cbytes)},
                    "layers": [{"mediaType": "application/vnd.oci.image.layer.v1.tar",
                                "digest": layer_digest, "size": layer_size,
                                "annotations": {"org.opencontainers.image.title": name}}],
                    "annotations": labels}
        digest = reg.put_manifest(a.tag, manifest)
    print(f"pushed {a.registry}/{a.repository}:{a.tag}@{digest}")


if __name__ == "__main__":
    main()

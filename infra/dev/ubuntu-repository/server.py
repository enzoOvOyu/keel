"""Read-through Ubuntu archive and searchable catalogue of signed package indexes."""

import datetime
import email.utils
import hashlib
import http.server
import json
import lzma
import os
from pathlib import Path
import re
import shutil
import sqlite3
import subprocess
import tempfile
import threading
import time
import urllib.parse
import urllib.request

ROOT = Path(os.environ.get("ARCHIVE_CACHE", "/archive"))
KEYRING = "/usr/share/keyrings/ubuntu-archive-keyring.gpg"
ORIGINS = {
    "amd64": "https://archive.ubuntu.com/ubuntu",
    "arm64": "https://ports.ubuntu.com/ubuntu-ports",
}
SUITES = os.environ.get("UBUNTU_SUITES", "noble resolute").split()
COMPONENTS = ("main", "restricted", "universe", "multiverse")
DATABASE = ROOT / "catalog.sqlite3"


def fetch(url, dest, expected=None):
    dest.parent.mkdir(parents=True, exist_ok=True)
    if dest.suffix == ".deb":
        with tempfile.TemporaryDirectory(dir=dest.parent) as folder:
            staged = Path(folder) / dest.name
            subprocess.run(
                [
                    "/usr/lib/apt/apt-helper",
                    "download-file",
                    url,
                    str(staged),
                    "SHA256:" + expected,
                ],
                check=True,
                capture_output=True,
                timeout=600,
            )
            os.replace(staged, dest)
        return
    with tempfile.NamedTemporaryFile(dir=dest.parent, delete=False) as temp:
        digest = hashlib.sha256()
        try:
            with urllib.request.urlopen(url, timeout=60) as response:
                while chunk := response.read(262144):
                    digest.update(chunk)
                    temp.write(chunk)
            if expected and digest.hexdigest() != expected:
                raise ValueError("SHA256 mismatch: " + url)
            temp.flush()
            os.replace(temp.name, dest)
        finally:
            Path(temp.name).unlink(missing_ok=True)


def packages(index):
    with lzma.open(index, "rt", encoding="utf-8", errors="replace") as stream:
        fields = {}
        for line in stream:
            if line == "\n":
                if "Filename" in fields:
                    yield fields
                fields = {}
            else:
                key, sep, val = line.partition(": ")
                if sep and key in {
                    "Package",
                    "Version",
                    "Filename",
                    "Architecture",
                    "SHA256",
                }:
                    fields[key] = val.strip()
        if "Filename" in fields:
            yield fields


def index_pocket(db, arch, suite, pocket):
    origin = ORIGINS[arch]
    if arch == "amd64" and pocket.endswith("-security"):
        origin = "https://security.ubuntu.com/ubuntu"
    base = ROOT / arch / "dists" / pocket
    staged = base / "InRelease.next"
    fetch(origin + "/dists/" + pocket + "/InRelease", staged)
    subprocess.run(
        ["gpgv", "--keyring", KEYRING, str(staged)], check=True, capture_output=True
    )
    signed = staged.read_text()
    if not re.search(r"^Origin: Ubuntu$", signed, re.M) or not re.search(
        r"^Suite: " + re.escape(pocket) + r"$", signed, re.M
    ):
        raise ValueError("Unexpected signed release for " + pocket)
    date = re.search(r"^Valid-Until: (.+)$", signed, re.M)
    if date and email.utils.parsedate_to_datetime(date[1]).timestamp() <= time.time():
        raise ValueError("Expired Ubuntu release " + pocket)
    old = base / "InRelease"
    if (
        old.exists()
        and old.read_bytes() == staged.read_bytes()
        and db.execute(
            "select 1 from sync where arch=? and pocket=?", (arch, pocket)
        ).fetchone()
    ):
        staged.unlink()
        return
    SHA = signed.split("\nSHA256:\n", 1)[1]
    checks = {
        f: h for h, _, f in re.findall(r"^ ([a-f0-9]{64})\s+(\d+)\s+(\S+)$", SHA, re.M)
    }
    with db:
        db.execute("delete from packages where arch=? and pocket=?", (arch, pocket))
        for component in COMPONENTS:
            path = f"{component}/binary-{arch}/Packages.xz"
            if path not in checks:
                continue
            link = base / path
            blob = link.parent / "by-hash" / "SHA256" / checks[path]
            if not blob.exists():
                fetch(
                    origin + "/dists/" + pocket + "/" + str(blob.relative_to(base)),
                    blob,
                    checks[path],
                )
            rows = (
                (
                    arch,
                    suite,
                    pocket,
                    component,
                    p["Package"],
                    p["Version"],
                    p["Filename"],
                    p["SHA256"],
                )
                for p in packages(blob)
            )
            db.executemany(
                "insert or ignore into packages values(?,?,?,?,?,?,?,?)", rows
            )
            temp = link.with_suffix(".new")
            temp.unlink(missing_ok=True)
            os.link(blob, temp)
            os.replace(temp, link)
        db.execute(
            "insert or replace into sync values(?,?,?)",
            (arch, pocket, datetime.datetime.now(datetime.timezone.utc).isoformat()),
        )
    os.replace(staged, old)
    print("Indexed", arch, pocket, flush=True)


def sync():
    db = sqlite3.connect(DATABASE, timeout=90)
    while True:
        for suite in SUITES:
            for pocket in (suite + "-updates", suite + "-security", suite):
                for arch in ORIGINS:
                    try:
                        index_pocket(db, arch, suite, pocket)
                    except Exception as exc:
                        print(
                            "Archive index failed:", arch, pocket, str(exc), flush=True
                        )
        time.sleep(21600)


def deb_version(left, right):
    def parts(v):
        epoch, sep, rest = v.partition(":")
        upstream, dash, revision = (rest if sep else v).rpartition("-")
        return (int(epoch) if sep else 0, upstream if dash else revision, revision if dash else "0")

    def compare(a, b):
        def order(c):
            if c == "~": return -1
            if not c or c.isdigit(): return 0
            return ord(c) if c.isalpha() else ord(c) + 256

        while a or b:
            while (a and not a[0].isdigit()) or (b and not b[0].isdigit()):
                difference = order(a[:1]) - order(b[:1])
                if difference: return difference
                a, b = a[1:], b[1:]
            x, y = re.match(r"[0-9]*", a)[0], re.match(r"[0-9]*", b)[0]
            difference = int(x or 0) - int(y or 0)
            if difference: return difference
            a, b = a[len(x):], b[len(y):]
        return 0

    a, b = parts(left), parts(right)
    return (a[0] - b[0]) or compare(a[1], b[1]) or compare(a[2], b[2])


class Handler(http.server.BaseHTTPRequestHandler):
    def send_file(self, path):
        self.send_response(200)
        self.send_header("Content-Length", str(path.stat().st_size))
        self.end_headers()
        if self.command != "HEAD":
            with path.open("rb") as stream:
                shutil.copyfileobj(stream, self.wfile)

    def do_HEAD(self):
        self.do_GET()

    def do_GET(self):
        url = urllib.parse.urlsplit(self.path)
        parts = [urllib.parse.unquote(part) for part in url.path.strip("/").split("/")]
        try:
            with sqlite3.connect(DATABASE, timeout=4) as db:
                if parts == ["catalog"]:
                    self.catalog(db, dict(urllib.parse.parse_qsl(url.query)))
                    return
                if (
                    len(parts) < 3
                    or parts[0] not in ORIGINS
                    or parts[1] not in ("dists", "pool")
                    or any(
                        not re.fullmatch(r"[a-zA-Z0-9_.+:~-]+", s) or s in (".", "..")
                        for s in parts
                    )
                ):
                    self.send_error(404)
                    return
                arch = parts[0]
                dest = ROOT.joinpath(*parts)
                if not dest.is_file():
                    if parts[1] != "pool" or not parts[-1].endswith(".deb"):
                        self.send_error(404)
                        return
                    relative = "/".join(parts[1:])
                    row = db.execute(
                        "select sha from packages where arch=? and file=? limit 1",
                        (arch, relative),
                    ).fetchone()
                    if not row:
                        self.send_error(404)
                        return
                    fetch(
                        ORIGINS[arch] + "/" + urllib.parse.quote(relative, safe="/+~:"),
                        dest,
                        row[0],
                    )
                self.send_file(dest)
        except (BrokenPipeError, ConnectionResetError):
            return
        except (ValueError, OverflowError):
            self.send_error(400)
        except Exception as exc:
            print(str(exc), flush=True)
            self.send_error(503)

    def catalog(self, db, q):
        arch = q.get("architecture", "")
        suite = q.get("suite", "")
        kind = q.get("kind", "package")
        if arch not in ORIGINS or suite not in SUITES:
            self.send_error(422)
            return
        where = "arch=? and suite=?"
        args = [arch, suite]
        if q.get("exact"):
            where += " and name=? and version=?"
            args.extend([q["exact"], q.get("version", "")])
        if q.get("sha256"):
            where += " and sha=?"
            args.append(q["sha256"])
        if kind == "kernel":
            where += " and (name glob 'linux-image-[0-9]*-generic' or name glob 'linux-image-[0-9]*-nvidia*')"
        elif kind == "driver":
            # Transitional metapackages have a different version branch from their name.
            where += " and name glob 'nvidia-driver-[0-9]*' and cast(substr(name,15) as integer)=cast(version as integer)"
        elif kind != "package":
            self.send_error(400)
            return
        search = q.get("q", "").strip().lower()[:150]
        for token in search.split():
            where += " and (instr(name,?)>0 or instr(version,?)>0)"
            args.extend([token, token])
        db.create_collation("deb_version", deb_version)
        base = " from packages where " + where + " group by name,version,sha"
        total = db.execute(
            "select count(*) from (select 1" + base + ")", args
        ).fetchone()[0]
        stamp = db.execute(
            "select max(at) from sync where arch=? and (pocket=? or pocket like ?)",
            (arch, suite, suite + "-%"),
        ).fetchone()[0]
        if stamp is None:
            self.send_error(503, "Official indexes are synchronizing")
            return
        items = []
        order = "name,version collate deb_version desc,sha"
        if kind in ("driver", "kernel"):
            order = "version collate deb_version desc,name,sha"
        order_args = []
        if search:
            order = "(name=?) desc,(instr(name,?)=1) desc," + order
            order_args = [search, search]
        for name, ver, component, sha, file in db.execute(
            "select name,version,min(component),sha,min(file)"
            + base
            + " order by "
            + order
            + " limit ? offset ?",
            [
                *args, *order_args,
                max(1, min(200, int(q.get("limit", 40)))),
                max(0, int(q.get("offset", 0))),
            ],
        ):
            row = dict(
                name=name,
                version=ver,
                suite=suite,
                architecture=arch,
                component=component,
                sha256=sha,
                file=file,
            )
            if kind == "kernel":
                release = name.removeprefix("linux-image-")
                row["kernel_release"] = release
                hdr = db.execute(
                    "select name,version,sha from packages where arch=? and suite=? and name=? and version=? limit 1",
                    (arch, suite, "linux-headers-" + release, ver),
                ).fetchone()
                if hdr:
                    row.update(
                        zip(("headers_name", "headers_version", "headers_sha256"), hdr)
                    )
            items.append(row)
        data = json.dumps(
            {
                "items": items,
                "total": total,
                "synced_at": stamp,
                "source_url": ORIGINS[arch],
            }
        ).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(data)


if __name__ == "__main__":
    ROOT.mkdir(parents=True, exist_ok=True)
    with sqlite3.connect(DATABASE) as db:
        db.executescript(
            "pragma journal_mode=WAL; create table if not exists packages(arch,suite,pocket,component,name,version,file,sha,primary key(arch,pocket,file)); create index if not exists names on packages(arch,suite,name,version); create index if not exists paths on packages(arch,file); create table if not exists sync(arch,pocket,at,primary key(arch,pocket));"
        )
    threading.Thread(target=sync, daemon=True).start()
    http.server.ThreadingHTTPServer(("", 8090), Handler).serve_forever()

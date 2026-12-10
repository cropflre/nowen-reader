#!/usr/bin/env python3
"""Exercise an actual native FPK on Linux as an unprivileged application user."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import http.cookiejar
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import tarfile
import tempfile
import urllib.request


def unpack(package, root, target):
    with tarfile.open(package, "r:*") as archive:
        archive.extractall(root, filter="data")
    with tarfile.open(root / "app.tgz", "r:gz") as app:
        app.extractall(target, filter="data")


def pdf_fixture(path):
    stream = b"0 0 20 20 re f\n"
    objects = [
        b"<< /Type /Catalog /Pages 2 0 R >>",
        b"<< /Type /Pages /Count 1 /Kids [3 0 R] >>",
        b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 72 72] /Contents 4 0 R >>",
        f"<< /Length {len(stream)} >>\nstream\n".encode() + stream + b"endstream",
    ]
    data = bytearray(b"%PDF-1.4\n")
    offsets = []
    for number, obj in enumerate(objects, 1):
        offsets.append(len(data))
        data.extend(f"{number} 0 obj\n".encode() + obj + b"\nendobj\n")
    xref = len(data)
    data.extend(b"xref\n0 5\n0000000000 65535 f \n")
    for offset in offsets:
        data.extend(f"{offset:010d} 00000 n \n".encode())
    data.extend(f"trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n".encode())
    path.write_bytes(data)


def check_tools(target, work):
    def tool(name, *args):
        return subprocess.check_output([str(target / "tools" / name), *args], cwd=work, timeout=60)

    pdf_fixture(work / "book.pdf")
    assert b"Pages:" in tool("pdfinfo", "book.pdf")
    tool("pdftoppm", "-singlefile", "-png", "book.pdf", "poppler")
    tool("mutool", "draw", "-q", "-o", "mupdf.png", "book.pdf")
    for filename in ("poppler.png", "mupdf.png"):
        assert (work / filename).read_bytes().startswith(b"\x89PNG\r\n\x1a\n"), filename

    tool("cwebp", "-quiet", "poppler.png", "-o", "cover.webp")
    assert (work / "cover.webp").read_bytes()[8:12] == b"WEBP"
    tool("ffmpeg", "-v", "error", "-i", "cover.webp", "-frames:v", "1", "decoded.png")
    assert b'"codec_name": "png"' in tool("ffprobe", "-v", "error", "-show_streams",
                                        "-of", "json", "decoded.png")
    tool("7z", "a", "comic.cb7", "decoded.png")
    assert tool("7z", "x", "-so", "comic.cb7", "decoded.png") == (work / "decoded.png").read_bytes()


def smoke(package, arch, version, root):
    target, data, share = (root / name for name in ("target", "app data", "书 库"))
    unpack(package, root, target)
    with socket.socket() as listener:
        listener.bind(("127.0.0.1", 0))
        port = listener.getsockname()[1]
    env = {
        "PATH": "/usr/bin:/bin",
        "TRIM_APPDEST": str(target),
        "TRIM_PKGVAR": str(data),
        "TRIM_DATA_SHARE_PATHS": str(share),
        "TRIM_SERVICE_PORT": str(port),
        "TRIM_TEMP_LOGFILE": str(root / "hook-error.log"),
    }

    def hook(name, *args, expected=0):
        result = subprocess.run([str(root / "cmd" / name), *args], env=env, capture_output=True, timeout=130)
        assert result.returncode == expected, (name, args, result.returncode, result.stderr.decode())

    def request(path, payload=None):
        body = json.dumps(payload).encode() if payload else None
        req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", body,
                                     {"Content-Type": "application/json"})
        with opener.open(req, timeout=8) as response:
            return response.read()

    opener = urllib.request.build_opener(urllib.request.ProxyHandler({}),
                                        urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
    try:
        hook("install_init")
        assert not data.exists()
        hook("main", "status", expected=3)
        data.mkdir()
        share.mkdir()
        hook("install_callback")
        hook("install_callback")
        assert (share / "comics").is_dir() and (share / "novels").is_dir()
        check_tools(target, share / "comics")

        # A stale PID belonging to another process must not be signalled.
        (data / "run/server.pid").write_text(f"{os.getpid()}\n")
        hook("main", "stop")
        assert not (data / "run/server.pid").exists()
        with ThreadPoolExecutor(2) as executor:
            starts = [executor.submit(hook, "main", "start") for _ in range(2)]
            for started in starts:
                started.result()
        hook("main", "status")
        health = json.loads(request("/api/health"))
        assert health["status"] == "ok" and health["version"] == f"v{version}", health
        assert (health["runtime"]["os"], health["runtime"]["arch"]) == ("linux", arch), health
        html = request("/")
        assert b"<html" in html.lower() and b"assets/" in html, "Missing embedded frontend"
        account = {"username": "fpk-check", "password": "local-smoke-test"}
        assert json.loads(request("/api/auth/register", account))["user"]["role"] == "admin"

        hook("upgrade_init")
        hook("main", "status", expected=3)
        shutil.rmtree(target)
        unpack(package, root, target)
        hook("upgrade_callback")
        hook("config_init")
        hook("config_callback")
        hook("main", "start")
        assert json.loads(request("/api/auth/login", account))["user"]["username"] == account["username"]
        assert (share / "comics/comic.cb7").is_file()
        hook("uninstall_init")
        hook("main", "status", expected=3)
        hook("uninstall_callback")
        assert (data / "data/nowen-reader.db").is_file()
        assert (share / "comics/book.pdf").is_file()
    except Exception:
        for log in (root / "hook-error.log", data / "logs/server.log", data / "logs/server.log.1"):
            if log.exists():
                print(f"--- {log.name} ---\n{log.read_text(errors='replace')[-8000:]}", flush=True)
        raise
    finally:
        if (data / "run/server.pid").exists():
            hook("main", "stop")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("package", type=Path)
    parser.add_argument("--arch", required=True)
    parser.add_argument("--version", required=True)
    args = parser.parse_args()
    if os.geteuid() == 0:
        parser.error("Run this test as a non-root Linux user")
    with tempfile.TemporaryDirectory(prefix="nowen-fpk-smoke-") as temporary:
        smoke(args.package.resolve(), args.arch, args.version, Path(temporary))
    print(f"{args.arch}: packaged media tools, Web UI, SQLite, app lifecycle and data retention passed")


if __name__ == "__main__":
    main()

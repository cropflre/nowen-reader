#!/usr/bin/env python3
"""Build and inspect a Docker-based fnOS package using the official fnpack."""
import argparse
import base64
from datetime import datetime, timezone
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import ssl
import struct
import subprocess
import tarfile
import tempfile

ROOT = Path(__file__).resolve().parents[2]
HERE = Path(__file__).resolve().parent


def png_size(data):
    if data[:8] != b"\x89PNG\r\n\x1a\n":
        raise ValueError("Expected a PNG icon")
    return struct.unpack(">II", data[16:24])


def archive_files(archive):
    result = {}
    for member in archive.getmembers():
        if member.isfile():
            name = member.name.removeprefix("./")
            result[name] = (member, archive.extractfile(member).read())
    return result


def verify_signature(files, certificate):
    embedded = ssl.PEM_cert_to_DER_cert(files["META-INF/developer.crt"][1].decode("ascii"))
    expected = ssl.PEM_cert_to_DER_cert(certificate.read_text(encoding="ascii"))
    fingerprint = hashlib.sha256(expected).hexdigest()
    signature = json.loads(files["META-INF/signature.json"][1])
    if (embedded != expected or signature["algorithm"] != "RSA-SHA256"
            or signature["certificate_sha256"] != fingerprint
            or not base64.b64decode(signature["signature"], validate=True)):
        raise ValueError("FPK 开发者证书或签名记录不匹配")
    checksums = json.loads(files["META-INF/checksums.json"][1])
    payload = {name: hashlib.sha256(content).hexdigest()
               for name, (_, content) in files.items() if not name.startswith("META-INF/")}
    recorded = {item["path"]: item["sha256"] for item in checksums["files"]}
    if checksums["hash"] != "sha256" or len(recorded) != len(checksums["files"]) or recorded != payload:
        raise ValueError("FPK 签名校验清单与包内文件不一致")
    return fingerprint


def verify_package(package, version, image, description, certificate=None):
    with tarfile.open(package, "r:*") as outer:
        files = archive_files(outer)
    manifest = files["manifest"][1].decode("utf-8")
    fields = {}
    for line in manifest.splitlines():
        if "=" in line:
            key, value = line.split("=", 1)
            fields[key.strip()] = value.strip().strip("`")
    expected = {"appname": "nowen-reader", "display_name": "弄文阅读", "version": version, "platform": "all",
                "desktop_applaunchname": "nowen-reader.Application", "service_port": "6680"}
    for key, value in expected.items():
        if fields.get(key) != value:
            raise ValueError(f"Manifest mismatch: {key}")
    if fields.get("desc") != description:
        raise ValueError("Packaged application description was changed or truncated")
    for name, size in (("ICON.PNG", 64), ("ICON_256.PNG", 256)):
        if png_size(files[name][1]) != (size, size):
            raise ValueError(f"Incorrect icon size: {name}")
    # fnpack stores app/ as a nested archive; cmd/ and config/ are outer files.
    with tarfile.open(fileobj=io.BytesIO(files["app.tgz"][1]), mode="r:*") as app:
        app_files = archive_files(app)
    compose_tpl = app_files["docker/docker-compose.yaml.tpl"][1].decode("utf-8")
    compose = app_files["docker/docker-compose.yaml"][1].decode("utf-8")
    if "# __ACCESSIBLE_VOLUMES__" not in compose_tpl:
        raise ValueError("docker-compose.yaml.tpl must declare the # __ACCESSIBLE_VOLUMES__ marker")
    for label, content in (("docker-compose.yaml.tpl", compose_tpl), ("docker-compose.yaml", compose)):
        if f"image: {image}" not in content or "{{IMAGE}}" in content:
            raise ValueError(f"Packaged Docker image in {label} does not match release.json")
        for token in ("TRIM_PKGVAR", "TRIM_DATA_SHARE_PATHS", "TRIM_UID", "TRIM_GID"):
            if token not in content:
                raise ValueError(f"Missing fnOS runtime variable in {label}: {token}")
    ui = json.loads(app_files["ui/config"][1])[".url"]["nowen-reader.Application"]
    if ui["port"] != "6680" or ui["protocol"] != "http" or ui["title"] != "弄文阅读":
        raise ValueError("Desktop entry name, protocol, or service port disagrees")
    for size in (64, 256):
        if app_files[f"ui/images/icon_{size}.png"][1] != files["ICON.PNG" if size == 64 else "ICON_256.PNG"][1]:
            raise ValueError("Desktop and application center icons disagree")
    json.loads(files["config/privilege"][1])
    resource = json.loads(files["config/resource"][1])
    if resource["data-share"]["shares"] != [{"name": "nowen-reader"}]:
        raise ValueError("Compose requires exactly one application book share")
    for hook in ("main", "render_compose", "install_init", "install_callback", "upgrade_init", "upgrade_callback",
                 "uninstall_init", "uninstall_callback", "config_init", "config_callback"):
        if f"cmd/{hook}" not in files:
            raise ValueError(f"Missing lifecycle hook: {hook}")
    if b"TRIM_DATA_ACCESSIBLE_PATHS" not in files["cmd/render_compose"][1]:
        raise ValueError("render_compose must handle TRIM_DATA_ACCESSIBLE_PATHS")
    for hook in ("main", "install_callback", "config_callback", "upgrade_callback"):
        if b"render_compose" not in files[f"cmd/{hook}"][1]:
            raise ValueError(f"{hook} must invoke render_compose to synchronize accessible mounts")
    if b"TRIM_PKGVAR" in files["cmd/install_init"][1] or b"mkdir" in files["cmd/install_init"][1]:
        raise ValueError("install_init must not create runtime directories before fnOS prepares them")
    for hook in ("install_callback", "upgrade_init"):
        if b'${TRIM_PKGVAR}/cache/pages' not in files[f"cmd/{hook}"][1]:
            raise ValueError("Nested page cache must be prepared by the package user")
    for name, (member, content) in files.items():
        if name.startswith("cmd/"):
            if not member.mode & 0o111 or not content.startswith(b"#!/bin/bash\n") or b"\r" in content:
                raise ValueError(f"Invalid lifecycle script permissions or line endings: {name}")
    if certificate is not None:
        return verify_signature(files, certificate)
    return None


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--fnpack", default=os.environ.get("FNPACK_BIN") or shutil.which("fnpack"))
    parser.add_argument("--out", type=Path, default=ROOT / "dist/fpk")
    parser.add_argument("--release-file", type=Path, default=HERE / "release.json")
    parser.add_argument("--signing-key", type=Path)
    parser.add_argument("--signing-cert", type=Path)
    args = parser.parse_args()
    if not args.fnpack:
        parser.error("Pass --fnpack /path/to/official/fnpack or set FNPACK_BIN")
    if bool(args.signing_key) != bool(args.signing_cert):
        parser.error("签名需要同时提供 --signing-key 和 --signing-cert")
    fnpack = str(Path(args.fnpack).resolve())
    release = json.loads(args.release_file.read_text(encoding="utf-8"))
    version, image = release["version"], release["image"]
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        raise ValueError("FPK version must be X.Y.Z")
    if not re.fullmatch(rf"cropflre/nowen-reader:v{re.escape(version)}@sha256:[a-f0-9]{{64}}", image):
        raise ValueError("The versioned image must include its immutable registry digest")
    description = "".join(line.strip() for line in (HERE / "app-description.html").read_text(encoding="utf-8").splitlines())
    if "`" in description:
        raise ValueError("Description cannot contain fnpack's backtick delimiter")
    args.out = args.out.resolve()
    args.out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="nowen-reader-fpk-") as temporary:
        temporary = Path(temporary)
        source = temporary / "nowen-reader"
        shutil.copytree(HERE / "template", source)
        for name, replacements in (
            ("manifest", {"VERSION": version, "DESCRIPTION": description}),
            ("app/docker/docker-compose.yaml.tpl", {"IMAGE": image}),
        ):
            path = source / name
            text = path.read_text(encoding="utf-8")
            for key, value in replacements.items():
                text = text.replace("{{" + key + "}}", value)
            if re.search(r"\{\{[A-Z_]+\}\}", text):
                raise ValueError(f"Unresolved template variable: {name}")
            path.write_text(text, encoding="utf-8", newline="\n")
        # Ship a valid default docker-compose.yaml alongside the template for initial install.
        tpl_lines = (source / "app/docker/docker-compose.yaml.tpl").read_text(encoding="utf-8").splitlines()
        default_compose = "\n".join(line for line in tpl_lines if line != "      # __ACCESSIBLE_VOLUMES__") + "\n"
        (source / "app/docker/docker-compose.yaml").write_text(default_compose, encoding="utf-8", newline="\n")
        for path in (source / "cmd").iterdir():
            path.write_text(path.read_text(encoding="utf-8"), encoding="utf-8", newline="\n")
            path.chmod(0o755)
        icons = source / "app/ui/images"
        icons.mkdir(parents=True, exist_ok=True)
        for size, filename in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
            icon = ROOT / f"docs/assets/nowen-reader-fnos-icon-{size}.png"
            if png_size(icon.read_bytes()) != (size, size):
                raise ValueError(f"Incorrect source icon size: {icon}")
            shutil.copyfile(icon, source / filename)
            shutil.copyfile(icon, icons / f"icon_{size}.png")
        tool = subprocess.run([fnpack, "--help"], check=True, capture_output=True, text=True).stdout
        print(tool.split("Usage:")[0].strip(), flush=True)
        command = [fnpack, "build", "-d", str(source)]
        if args.signing_key and args.signing_cert:
            command += ["--key", str(args.signing_key.resolve()), "--cert", str(args.signing_cert.resolve())]
        subprocess.run(command, cwd=temporary, check=True)
        candidates = list(temporary.rglob("*.fpk"))
        if len(candidates) != 1:
            raise ValueError(f"Expected one generated FPK, found {len(candidates)}")
        package = candidates[0]
        fingerprint = verify_package(package, version, image, description, args.signing_cert)
        suffix = "-fnos-signed" if fingerprint else ""
        destination = args.out / f"nowen-reader-{version}{suffix}.fpk"
        shutil.copyfile(package, destination)
    digest = hashlib.sha256(destination.read_bytes()).hexdigest()
    (args.out / "SHA256SUMS").write_text(f"{digest}  {destination.name}\n", encoding="utf-8", newline="\n")
    metadata = {**release, "package": destination.name, "bytes": destination.stat().st_size,
                "sha256": digest, "built_at": datetime.now(timezone.utc).isoformat(),
                "fnpack": tool.split("Usage:")[0].strip(), "package_contents_verified": True,
                "developer_certificate_sha256": fingerprint,
                "physical_fnos_acceptance": "not performed"}
    (args.out / "package-info.json").write_text(json.dumps(metadata, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"Verified: {destination}\nSHA-256: {digest}")


if __name__ == "__main__":
    main()

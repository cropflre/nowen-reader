#!/usr/bin/env python3
"""Build, sign, or inspect standalone fnOS packages for Linux amd64 and arm64."""
import argparse
import hashlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import tarfile
import tempfile

from fpk_common import archive_files, png_size, verify_signature

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
NATIVE = HERE / "native"
APP = "nowen-reader-native"
TITLE = "弄文阅读（原生版）"
PORT = "6681"
PLATFORMS = {"amd64": ("x86", 62, "x86_64"), "arm64": ("arm", 183, "aarch64")}
TOOLS = ("7z", "pdfinfo", "pdftoppm", "mutool", "cwebp", "ffmpeg", "ffprobe")
HOOKS = ("main", "install_init", "install_callback", "upgrade_init", "upgrade_callback",
         "uninstall_init", "uninstall_callback", "config_init", "config_callback")


def require(condition, message):
    if not condition:
        raise ValueError(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def check_elf(name, data, machine, static=False):
    require(data.startswith(b"\x7fELF\x02\x01\x01") and len(data) >= 64, f"Not a 64-bit ELF: {name}")
    require(struct.unpack_from("<H", data, 18)[0] == machine, f"Incorrect CPU architecture: {name}")
    if static:
        offset = struct.unpack_from("<Q", data, 32)[0]
        size, count = struct.unpack_from("<HH", data, 54)
        require(size >= 56 and count > 0 and offset + size * count <= len(data), "Invalid ELF program headers")
        require(all(struct.unpack_from("<I", data, offset + size * i)[0] != 3 for i in range(count)),
                "Reader server must be statically linked")


def read_manifest(content):
    return dict((key.strip(), value.strip().strip("`"))
                for key, value in (line.split("=", 1) for line in content.decode().splitlines() if "=" in line))


def read_files(archive):
    names = set()
    for member in archive.getmembers():
        name = member.name.removeprefix("./").rstrip("/")
        require(name not in names, f"Duplicate archive entry: {name}")
        require(not name.startswith("/") and ".." not in Path(name).parts and (member.isfile() or member.isdir()),
                f"Invalid archive entry: {name}")
        names.add(name)
    return archive_files(archive)


def load_package(package):
    with tarfile.open(package, "r:*") as outer:
        files = read_files(outer)
    with tarfile.open(fileobj=io.BytesIO(files["app.tgz"][1]), mode="r:*") as app:
        app_files = read_files(app)
    return files, app_files


def verify(package, arch, version, commit, certificate=None, expect_signed=False):
    files, app_files = load_package(package)
    platform, machine, musl_arch = PLATFORMS[arch]
    manifest = read_manifest(files["manifest"][1])
    expected = {"appname": APP, "platform": platform, "version": version, "display_name": TITLE,
                "service_port": PORT, "desktop_applaunchname": f"{APP}.Application",
                "desktop_uidir": "ui", "ctl_stop": "true", "checkport": "true"}
    for key, value in expected.items():
        require(manifest.get(key) == value, f"Incorrect manifest field: {key}")
    require("install_dep_apps" not in manifest, "Native FPK must be self-contained")
    require(json.loads(files["config/privilege"][1]) == {
        "defaults": {"run-as": "package"}, "username": APP, "groupname": APP,
    }, "Incorrect fnOS package identity or privilege")
    require(json.loads(files["config/resource"][1]) == {
        "data-share": {"shares": [{"name": APP}]},
    }, "Unexpected resource in native FPK")
    require(not any(name.startswith("docker/") for name in app_files), "Unexpected Docker payload")
    entry = json.loads(app_files["ui/config"][1])[".url"][f"{APP}.Application"]
    require((entry["port"], entry["protocol"], entry["title"], entry["url"]) == (PORT, "http", TITLE, "/"),
            "Desktop entry differs from service configuration")
    for size, icon in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
        require(png_size(files[icon][1]) == (size, size) and
                app_files[f"ui/images/icon_{size}.png"][1] == files[icon][1], f"Invalid {size}px icon")

    def executable(entries, name):
        member, content = entries[name]
        require(member.mode & 0o111, f"Missing executable permission: {name}")
        return content

    for hook in HOOKS:
        content = executable(files, f"cmd/{hook}")
        require(content.startswith(b"#!/bin/bash\n") and b"\r" not in content, f"Invalid hook: {hook}")
    binary = executable(app_files, "bin/nowen-reader")
    check_elf("nowen-reader", binary, machine, static=True)
    info = json.loads(app_files["build-info.json"][1])
    require(info == {"arch": arch, "version": version, "source_commit": commit, "binary_sha256": digest(binary)},
            "Reader binary provenance differs from requested release")
    loader = f"runtime/lib/ld-musl-{musl_arch}.so.1"
    check_elf(loader, executable(app_files, loader), machine)
    for tool in TOOLS:
        require(executable(app_files, f"tools/{tool}").startswith(b"#!/bin/sh\n"), f"Invalid tool launcher: {tool}")
        name = f"runtime/usr/bin/{'7zz' if tool == '7z' else tool}"
        check_elf(name, executable(app_files, name), machine)
    for name in ("fonts.conf", "alpine-packages.txt", "SOURCES.txt"):
        require(bool(app_files[f"runtime/{name}"][1]), f"Missing runtime file: {name}")
    signed = any(name.startswith("META-INF/") for name in files)
    require(signed == (expect_signed or certificate is not None), "Unexpected signature state")
    if signed:
        if certificate is None:
            with tempfile.TemporaryDirectory() as temporary:
                embedded = Path(temporary) / "developer.crt"
                embedded.write_bytes(files["META-INF/developer.crt"][1])
                fingerprint = verify_signature(files, embedded)
        else:
            fingerprint = verify_signature(files, certificate)
        info["developer_certificate_sha256"] = fingerprint
    return info


def fnpack(source, output, tool, key=None, cert=None):
    command = [str(Path(tool).resolve()), "build", "-d", str(source)]
    if key is None:
        command.append("--nosign")
    else:
        command += ["--key", str(key.resolve()), "--cert", str(cert.resolve())]
    subprocess.run(command, cwd=source.parent, check=True)
    candidates = list(source.parent.rglob("*.fpk"))
    require(len(candidates) == 1, f"fnpack produced {len(candidates)} packages")
    shutil.copyfile(candidates[0], output)


def build(args, source, output):
    platform, machine, _ = PLATFORMS[args.arch]
    shutil.copytree(NATIVE / "template", source)
    manifest = source / "manifest"
    manifest.write_text(manifest.read_text().replace("{{VERSION}}", args.version).replace("{{PLATFORM}}", platform))
    shutil.copyfile(ROOT / "LICENSE", source / "LICENSE")
    icons = source / "app/ui/images"
    icons.mkdir()
    for size, filename in ((64, "ICON.PNG"), (256, "ICON_256.PNG")):
        icon = ROOT / f"docs/assets/nowen-reader-fnos-icon-{size}.png"
        shutil.copyfile(icon, source / filename)
        shutil.copyfile(icon, icons / f"icon_{size}.png")
    for hook in (source / "cmd").iterdir():
        hook.chmod(0o755)
    app = source / "app"
    (app / "bin").mkdir()
    binary = app / "bin/nowen-reader"
    shutil.copyfile(args.binary, binary)
    binary.chmod(0o755)
    data = binary.read_bytes()
    check_elf(str(binary), data, machine, static=True)
    info = {"arch": args.arch, "version": args.version, "source_commit": args.commit, "binary_sha256": digest(data)}
    (app / "build-info.json").write_text(json.dumps(info, indent=2) + "\n")
    with tarfile.open(args.runtime, "r:gz") as runtime:
        runtime.extractall(app / "runtime", filter="data")
    (app / "tools").mkdir()
    for name in TOOLS:
        wrapper = app / "tools" / name
        shutil.copyfile(NATIVE / "tool", wrapper)
        wrapper.chmod(0o755)
    fnpack(source, output, args.fnpack)


def write_tree(root, files):
    for name, (member, content) in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(content)
        path.chmod(member.mode & 0o777)


def snapshot(files):
    return {name: (member.mode & 0o777, digest(content)) for name, (member, content) in files.items()}


def repack(args, source, output, key=None, cert=None):
    verify(args.package, args.arch, args.version, args.commit)
    files, app = load_package(args.package)
    # fnpack adds fresh checksum metadata when repacking.
    manifest_member, manifest = files.pop("manifest")
    original_manifest = read_manifest(manifest)
    manifest = b"\n".join(line for line in manifest.splitlines() if line.split(b"=", 1)[0].strip() != b"checksum") + b"\n"
    files.pop("app.tgz")
    write_tree(source, files)
    (source / "manifest").write_bytes(manifest)
    (source / "manifest").chmod(manifest_member.mode & 0o777)
    # fnpack inserts outer config files into app.tgz. Leave their copies out of
    # the source app/ directory so repacking recreates each entry exactly once.
    app_source = {}
    for name, item in app.items():
        if name.startswith("config/"):
            require(name in files and item[1] == files[name][1], f"Unexpected in-app configuration: {name}")
        else:
            app_source[name] = item
    write_tree(source / "app", app_source)
    fnpack(source, output, args.fnpack, key, cert)
    signed, signed_app = load_package(output)
    signed_manifest = read_manifest(signed["manifest"][1])
    original_manifest.pop("checksum", None)
    signed_manifest.pop("checksum", None)
    require(signed_manifest == original_manifest and snapshot(app) == snapshot(signed_app),
            "Signing changed the verified application payload")
    signed_files = {name: item for name, item in signed.items()
                    if name not in {"manifest", "app.tgz"} and not name.startswith("META-INF/")}
    require(snapshot(files) == snapshot(signed_files), "Signing changed verified outer package files")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--arch", required=True, choices=PLATFORMS)
    parser.add_argument("--version", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--fnpack", default=os.getenv("FNPACK_BIN") or shutil.which("fnpack"))
    commands = parser.add_subparsers(dest="action", required=True)
    build_parser = commands.add_parser("build")
    build_parser.add_argument("--binary", type=Path, required=True)
    build_parser.add_argument("--runtime", type=Path, required=True)
    build_parser.add_argument("--out", type=Path, required=True)
    sign_parser = commands.add_parser("sign")
    sign_parser.add_argument("package", type=Path)
    sign_parser.add_argument("--key", type=Path, required=True)
    sign_parser.add_argument("--cert", type=Path, required=True)
    sign_parser.add_argument("--out", type=Path, required=True)
    repack_parser = commands.add_parser("check-repack")
    repack_parser.add_argument("package", type=Path)
    verify_parser = commands.add_parser("verify")
    verify_parser.add_argument("package", type=Path)
    verify_parser.add_argument("--signed", action="store_true")
    verify_parser.add_argument("--cert", type=Path)
    args = parser.parse_args()
    require(re.fullmatch(r"[0-9]+\.[0-9]+\.[0-9]+", args.version), "Version must be X.Y.Z")
    require(re.fullmatch(r"[a-f0-9]{40}", args.commit), "Commit must be a full Git SHA")
    if args.action == "verify":
        print(json.dumps(verify(args.package, args.arch, args.version, args.commit, args.cert, args.signed)))
        return
    if not args.fnpack:
        parser.error("Set FNPACK_BIN or pass --fnpack /path/to/fnpack")
    if args.action == "check-repack":
        with tempfile.TemporaryDirectory(prefix="nowen-native-fpk-") as temporary:
            work = Path(temporary)
            repack(args, work / "source" / APP, work / "repack.fpk")
        print("Verified fnpack repack preserves the full candidate payload")
        return
    signing = args.action == "sign"
    suffix = "signed" if signing else "unsigned"
    name = f"nowen-reader-{args.version}-fnos-native-{args.arch}-{suffix}.fpk"
    args.out.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="nowen-native-fpk-") as temporary:
        source = Path(temporary) / "source" / APP
        output = Path(temporary) / name
        if signing:
            repack(args, source, output, args.key, args.cert)
        else:
            build(args, source, output)
        info = verify(output, args.arch, args.version, args.commit, args.cert if signing else None)
        checksum = digest(output.read_bytes())
        shutil.copyfile(output, args.out / name)
    (args.out / f"{name}.sha256").write_text(f"{checksum}  {name}\n")
    info.update({"package": name, "sha256": checksum, "physical_fnos_acceptance": "not performed"})
    (args.out / f"{name}.json").write_text(json.dumps(info, indent=2) + "\n")
    print(f"Verified {args.out / name}")


if __name__ == "__main__":
    main()

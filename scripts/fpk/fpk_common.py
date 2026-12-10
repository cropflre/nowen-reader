"""Utilities for fnpack archives and developer signature records."""
import base64
import hashlib
import json
import ssl
import struct
import subprocess
import tempfile
from pathlib import Path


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
    raw_signature = base64.b64decode(signature["signature"], validate=True)
    if (embedded != expected or signature["version"] != 1 or signature["algorithm"] != "RSA-SHA256"
            or signature["certificate_sha256"] != fingerprint
            or not raw_signature):
        raise ValueError("FPK 开发者证书或签名记录不匹配")
    checksums = json.loads(files["META-INF/checksums.json"][1])
    payload = {name: hashlib.sha256(content).hexdigest()
               for name, (_, content) in files.items() if not name.startswith("META-INF/")}
    recorded = {item["path"]: item["sha256"] for item in checksums["files"]}
    if checksums["hash"] != "sha256" or len(recorded) != len(checksums["files"]) or recorded != payload:
        raise ValueError("FPK 签名校验清单与包内文件不一致")
    # fnpack binds the exact checksum document to the developer certificate.
    message = b"FNPACK-SIGNATURE-V1\n" + fingerprint.encode("ascii") + b"\n" + files["META-INF/checksums.json"][1]
    with tempfile.TemporaryDirectory(prefix="verify-fpk-signature-") as temporary:
        public_key = Path(temporary) / "public.pem"
        signature_file = Path(temporary) / "signature.bin"
        public_key.write_bytes(subprocess.check_output(
            ["openssl", "x509", "-in", str(certificate), "-pubkey", "-noout"],
        ))
        signature_file.write_bytes(raw_signature)
        result = subprocess.run(
            ["openssl", "dgst", "-sha256", "-verify", str(public_key), "-signature", str(signature_file)],
            input=message, capture_output=True,
        )
        if result.returncode != 0:
            raise ValueError("FPK RSA-SHA256 signature verification failed")
    return fingerprint

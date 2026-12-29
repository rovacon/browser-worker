"""Sign an already built Windows release ZIP. The signing key stays outside this repository."""
import base64
import hashlib
import json
from pathlib import Path
import subprocess
import sys
import zipfile

archive = Path(sys.argv[1])
with zipfile.ZipFile(archive) as z:
    version = z.read("version.txt").decode().strip()
    if version != Path("version.txt").read_text().strip() or "config.json" in z.namelist():
        raise SystemExit("Check version and package content")
data = json.dumps({"version": version, "sha256": hashlib.sha256(archive.read_bytes()).hexdigest()}).encode()
key = Path.home() / ".local/share/orderpin-worker/release.pem"
sig = subprocess.run(["openssl", "dgst", "-sha256", "-sign", str(key)], input=data, check=True, capture_output=True).stdout
archive.with_name("update.json").write_text(json.dumps({
    "payload": base64.b64encode(data).decode(),
    "signature": base64.b64encode(sig).decode(),
}))

"""The Zot image production runs, for the checks that start one (verify-zot-*.py)."""
import pathlib
import re
import sys

MANIFEST = pathlib.Path(__file__).resolve().parent.parent / "deploy/gitops/base/zot.yaml"


def production():
    """Read from the manifest, so a bump is checked on the image it brings."""
    pin = re.search(r"^ +repository: (\S+)\n +tag: (zot-\S+@sha256:[0-9a-f]{64})$", MANIFEST.read_text(), re.M)
    if not pin:
        sys.exit(f"{MANIFEST} pins no bex Zot image as `repository:` then `tag:`")
    return f"{pin[1]}:{pin[2]}"

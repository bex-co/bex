#!/usr/bin/env python3
"""Print the OpenSandbox lifecycle server's tenant-lookup bearer.

  python3 -I scripts/ops/lib/opensandbox_lookup_token.py <control-plane token file>

The bearer is hex(HMAC-SHA256(token, "bex-opensandbox-tenant-lookup-v1")), the
value bex-api's store.SandboxTenantLookupToken accepts on GET
/v1/sandbox-tenants and on no other route; the token cannot be recovered from
it. The token is read from a file so that it never reaches a command line.
A token the server's config renderer would refuse (32 to 256 of
[A-Za-z0-9._~-]) prints nothing and exits non-zero.
"""

import hashlib
import hmac
import re
import sys

PURPOSE = b"bex-opensandbox-tenant-lookup-v1"


def main() -> None:
    if len(sys.argv) != 2:
        sys.exit("usage: opensandbox_lookup_token.py <control-plane token file>")
    with open(sys.argv[1], "rb") as f:
        token = f.read()
    if not re.fullmatch(rb"[A-Za-z0-9._~-]{32,256}", token):
        sys.exit("source control-plane token has an unsupported format")
    sys.stdout.write(hmac.new(token, PURPOSE, hashlib.sha256).hexdigest())


if __name__ == "__main__":
    main()

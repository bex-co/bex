"""The web service keyvalue-inside.sh deploys on bex (w22/m985).

Inside a bex service RENDER=true, so render-sdk's Key Value provider hands
back the store's internal URL (`redis://red-…:6379`) instead of the external
one. Each GET finds the store KV_NAME by name in RENDER_WORKSPACE_ID with
auto_provision=False, SETs and GETs a key through the provider's client, and
answers what it used as JSON: the host, port, scheme and whether the URL
carried a password, and the value read back. It calls bex-api at the origin of
RENDER_API_URL, which bex sets on every service (the SDK appends /v1 itself;
without base_url it would call Render). Needs render-sdk and redis.
"""

import asyncio
import json
import os
import secrets
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from render import RenderAsync
from render.experimental.key_value import NameOwnerIdOptions


async def walk():
    render = RenderAsync(base_url=os.environ["RENDER_API_URL"].removesuffix("/v1"))
    key_value = render.experimental.key_value
    options = NameOwnerIdOptions(name=os.environ["KV_NAME"], auto_provision=False)
    info = await key_value.connection_info(options)
    client = await key_value.new_client(options)
    value = secrets.token_hex(4)
    try:
        await client.set("sdk-compat-inside", value, ex=300)
        got = (await client.get("sdk-compat-inside")).decode()
        tls = client.connection_pool.connection_class.__name__ == "SSLConnection"
    finally:
        await client.aclose()
    return {
        "render": os.environ.get("RENDER"),
        "host": info.host,
        "port": info.port,
        "scheme": "rediss" if tls else "redis",
        "credentialed": bool(info.password),
        "set": value,
        "got": got,
    }


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):  # noqa: N802 - http.server's name
        try:
            status, body = 200, asyncio.run(walk())
        except Exception as exc:  # noqa: BLE001 - the caller reads the failure
            status, body = 500, {"error": f"{type(exc).__name__}: {exc}"}
        payload = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)


ThreadingHTTPServer(("0.0.0.0", int(os.environ.get("PORT", "10000"))), Handler).serve_forever()

"""Drive bex Key Value with the unmodified Render Python SDK's provider (w22/m985).

Walks `render.experimental.key_value` as render-sdk's README documents it,
from outside bex: `new_client` provisions a store by name with
`auto_provision` and waits for `available`, a second call finds it by name,
a changed `maxmemory_policy` syncs and waits for `available` again,
`connection_info` parses the external URL, and the client SETs and GETs a key
over `rediss://` with the certificate and host name verified. A missing name
with `auto_provision=False` must raise. The store asks for `0.0.0.0/0` in its
`ip_allow_list`, as a store created with none admits no external client, on
Render as on bex (ADR021, Render create default).

Each step prints `PASS <step>` or `FAIL <step>: <error>`; the exit status is
the number of failed steps. A failure names the provider call and the HTTP
exchanges it made (method, path, status), never a password. The store it
provisions is deleted at the end.
Reads RENDER_API_KEY (a bex bearer token), RENDER_WORKSPACE_ID and BEX_API_URL
(the bare origin; the SDK appends /v1 itself). RENDER_USE_LOCAL_DEV and
RENDER_LOCAL_DEV_URL must be unset: either points the provider at localhost.
"""

import asyncio
import os
import secrets
import sys
import traceback

import redis
from render import RenderAsync
from render.client.errors import RenderError
from render.experimental.key_value import (
    InstanceConfiguration,
    IPAllowListEntry,
    MaxmemoryPolicy,
    NameOwnerIdOptions,
)
from render.public_api.api.key_value import delete_key_value, list_key_value, retrieve_key_value

for name in ("RENDER_USE_LOCAL_DEV", "RENDER_LOCAL_DEV_URL"):
    if os.environ.get(name):
        sys.exit(f"unset {name}: it points the provider at localhost")
os.environ.pop("RENDER", None)  # outside bex: the provider reads the external URL

failures = 0
run = secrets.token_hex(3)
store_name = f"sdk-compat-kv-py-{run}"
owner = os.environ["RENDER_WORKSPACE_ID"]
render = RenderAsync(base_url=os.environ["BEX_API_URL"])
key_value = render.experimental.key_value
exchanges = []
state = {}
everywhere = [IPAllowListEntry(cidr_block="0.0.0.0/0", description="sdk-compat")]
# Verified TLS, whatever the installed redis-py's defaults are.
verified = {"ssl_cert_reqs": "required", "ssl_check_hostname": True}


async def record(response):
    # The path and status only: no header (the token) and no body (the
    # connection strings carry the password).
    exchanges.append(f"{response.request.method} {response.request.url.path} -> {response.status_code}")


render.client.internal.get_async_httpx_client().event_hooks["response"].append(record)


async def step(name, fn):
    global failures
    exchanges.clear()
    try:
        detail = await fn()
        print(f"PASS {name}" + (f" ({detail})" if detail else ""), flush=True)
    except Exception as exc:  # noqa: BLE001 - every failure is a grade
        failures += 1
        said = str(exc).replace(state.get("password") or "\0", "<password>")
        print(f"FAIL {name}: {type(exc).__name__}: {said} [HTTP: {'; '.join(exchanges) or 'none'}]", flush=True)
        if os.environ.get("SDK_COMPAT_TRACE"):
            traceback.print_exc()


def options(policy):
    return NameOwnerIdOptions(
        name=store_name,
        auto_provision=InstanceConfiguration(plan="free", maxmemory_policy=policy, ip_allow_list=everywhere),
    )


async def stores_named(name):
    rows = await list_key_value.asyncio(client=render.client.internal, name=[name], owner_id=[owner])
    return [row.key_value for row in rows]


async def round_trip(client, value):
    try:
        await client.set(f"sdk-compat-{run}", value)
        got = await client.get(f"sdk-compat-{run}")
    finally:
        await client.aclose()
    assert got == value.encode(), got


async def provision():
    client = await key_value.new_client(options(MaxmemoryPolicy.ALLKEYS_LRU), **verified)
    rows = await stores_named(store_name)
    assert len(rows) == 1, rows
    store = rows[0]
    state["id"] = store.id
    assert store.status.value == "available", store.status
    assert store.options.maxmemory_policy == MaxmemoryPolicy.ALLKEYS_LRU, store.options
    await round_trip(client, "provisioned")
    return f"{store.id} created available, allkeys_lru, SET/GET over rediss"


async def find_again():
    info = await key_value.connection_info(options(MaxmemoryPolicy.ALLKEYS_LRU))
    calls = list(exchanges)
    assert info.username == state["id"], (info.username, state["id"])
    assert not any(call.startswith(("POST", "PATCH")) for call in calls), calls
    assert len(await stores_named(store_name)) == 1
    return f"the same {info.username}, no create or update: {'; '.join(calls)}"


async def sync_policy():
    client = await key_value.new_client(options(MaxmemoryPolicy.NOEVICTION), **verified)
    assert any(call.startswith(f"PATCH /v1/key-value/{state['id']}") for call in exchanges), exchanges
    store = await retrieve_key_value.asyncio(state["id"], client=render.client.internal)
    assert store.status.value == "available", store.status
    assert store.options.maxmemory_policy == MaxmemoryPolicy.NOEVICTION, store.options
    await round_trip(client, "synced")
    return "PATCH maxmemoryPolicy noeviction, available again, SET/GET"


async def connection_info():
    info = await key_value.connection_info(NameOwnerIdOptions(name=store_name, auto_provision=False))
    state["password"] = info.password
    assert info.username == state["id"], info.username
    assert info.port == 6379, info.port
    assert "keyvalue" in info.host and info.host.count(".") >= 2, info.host
    assert info.password and len(info.password) >= 16, "no password"
    alnum = info.password.isascii() and info.password.isalnum()
    return f"{info.username}@{info.host}:{info.port}, password of {len(info.password)} {'letters and digits' if alnum else 'characters, some not alphanumeric'}"


async def tls_verified():
    # The same URL with the certificate checked against the system CAs and
    # the host name: a wrong or self-signed certificate fails here.
    client = await key_value.new_client(NameOwnerIdOptions(name=store_name, auto_provision=False), **verified)
    try:
        await client.set(f"sdk-compat-{run}-tls", "verified", ex=60)
        got = await client.get(f"sdk-compat-{run}-tls")
        pool = client.connection_pool
        assert pool.connection_kwargs.get("ssl_cert_reqs") == "required", pool.connection_kwargs.get("ssl_cert_reqs")
    finally:
        await client.aclose()
    assert got == b"verified", got
    return f"rediss, certificate and host name verified (redis-py {redis.__version__})"


async def missing_refused():
    missing = f"sdk-compat-kv-missing-{run}"
    try:
        await key_value.connection_info(NameOwnerIdOptions(name=missing, auto_provision=False))
    except RenderError as exc:
        assert f"Unable to locate Key Value named '{missing}'" in str(exc), str(exc)
        assert not await stores_named(missing)
        return "RenderError: Unable to locate Key Value named …"
    raise AssertionError("expected RenderError")


async def delete():
    resp = await delete_key_value.asyncio_detailed(state.pop("id"), client=render.client.internal)
    assert resp.status_code == 204, resp.status_code
    assert not await stores_named(store_name)
    return "204, no store of that name left"


async def main():
    print(f"store {store_name} in {owner}", flush=True)
    await step("new_client(auto_provision) creates and waits for available", provision)
    if "id" in state:
        await step("connection_info(auto_provision) finds it by name again", find_again)
        await step("new_client(maxmemory_policy changed) syncs and waits for available", sync_policy)
        await step("connection_info parses the external URL", connection_info)
        await step("SET/GET over rediss with TLS verified", tls_verified)
    await step("auto_provision=False on a missing name raises", missing_refused)
    if "id" in state:
        await step("delete the store", delete)
    for row in await stores_named(store_name):
        await delete_key_value.asyncio_detailed(row.id, client=render.client.internal)
        print(f"cleanup: deleted {row.id}", file=sys.stderr)


asyncio.run(main())
sys.exit(failures)

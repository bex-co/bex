#!/usr/bin/env python3
"""Run psql on a database URI without its password on the command line.

  python3 scripts/ops/lib/psql_uri.py <VAR_NAME> <psql args...>

<VAR_NAME> is the environment variable that holds the URI. psql leaves a URI in
its arguments, which ps shows to every local user, so this passes the URI
without its password and hands the password over as PGPASSWORD. It refuses
libpq's other form, `host=... password=...`, when that holds a password. It
becomes psql, whose stdin, output and exit status are the caller's.
"""
import os
import sys
from urllib.parse import unquote


def split_password(uri):
    """`uri` without its password, and the password decoded ("" when it has none).

    Read as libpq reads it: the user and password end at the first `@` with no
    `/` before it, a `password` parameter wins over them, and `+` stays a plus.
    """
    scheme, separator, rest = uri.partition("://")
    if not separator:
        return uri, ""
    password = ""
    user, at, host = rest.partition("@")
    if at and "/" not in user:
        user, _, password = user.partition(":")
        rest = f"{user}@{host}"
    rest, _, query = rest.partition("?")
    kept = []
    for parameter in filter(None, query.split("&")):
        name, _, value = parameter.partition("=")
        if unquote(name) == "password":
            password = value
        else:
            kept.append(parameter)
    return f"{scheme}://{rest}{'?' if kept else ''}{'&'.join(kept)}", unquote(password)


def main():
    if len(sys.argv) < 2:
        sys.exit("usage: psql_uri.py <VAR_NAME> <psql args...>")
    if not os.environ.get(sys.argv[1]):
        sys.exit(f"error: {sys.argv[1]} is empty or not exported")
    value = os.environ[sys.argv[1]]
    # What libpq reads as a URI, and so what split_password can take one out of.
    if "password" in value and not value.startswith(("postgres://", "postgresql://")):
        sys.exit(f"error: {sys.argv[1]} holds a password but is no postgres:// URI; write it as one")
    uri, password = split_password(value)
    if password:
        os.environ["PGPASSWORD"] = password
    try:
        os.execvp("psql", ["psql", uri, *sys.argv[2:]])
    except FileNotFoundError:
        sys.exit("error: psql not found")


if __name__ == "__main__":
    main()

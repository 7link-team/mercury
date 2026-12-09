"""Connection settings shared by the perf scripts."""
import os
import re

import pymysql


def connect(**options):
    """Connect using IM_PERF_DSN, written as user[:password]@host:port/database."""
    dsn = os.environ.get("IM_PERF_DSN", "root@127.0.0.1:3306/im_perf")
    match = re.fullmatch(r"([^:@]+)(?::([^@]*))?@([^:/]+):(\d+)/(\w+)", dsn)
    if not match:
        raise SystemExit("IM_PERF_DSN must look like user[:password]@host:port/database")
    user, password, host, port, database = match.groups()
    return pymysql.connect(host=host, port=int(port), user=user, password=password or "",
                           database=database, charset="utf8mb4", **options)

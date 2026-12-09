"""Time the hot queries against a seeded database (see seed.py).

Each query runs three times and the best time is printed. Pass -x to print
EXPLAIN ANALYZE as well. The SQL mirrors internal/support/inbox.go, chat.go
and archive.go; keep them in step when those change.

    IM_PERF_DSN=root@127.0.0.1:3306/im_perf python bench.py [-x]
"""
import sys
import time

from common import connect

T, AGENT, REQUESTER, CONVERSATION = 1001, 10001, 1000001, 5000001
SUBJECT = "c.subject LIKE %s ESCAPE '!'"
BODY = ("EXISTS (SELECT 1 FROM messages AS hit WHERE hit.tenant_id = c.tenant_id "
        "AND hit.conversation_id = c.id AND hit.body LIKE %s ESCAPE '!')")


def like(term):
    return "%" + term.replace("!", "!!").replace("%", "!%").replace("_", "!_") + "%"


def inbox(me, agent=True, term="", limit=30):
    n = limit + 1
    mine_extra, mine_args, wait_extra, wait_args = "", [], "", []
    if term:
        mine_extra, mine_args = f" AND ({SUBJECT} OR {BODY})", [like(term), like(term)]
        wait_extra, wait_args = f" AND {SUBJECT}", [like(term)]
    owner = "c.agent_id" if agent else "c.requester_id"
    pick = (f"(SELECT c.tenant_id, c.id, c.created_at FROM conversations AS c "
            f"WHERE c.tenant_id = %s AND {owner} = %s{mine_extra} ORDER BY c.created_at DESC, c.id DESC LIMIT %s)")
    args = [T, me] + mine_args + [n]
    if agent:
        pick += (" UNION ALL (SELECT /*+ INDEX(c conversation_waiting) */ c.tenant_id, c.id, c.created_at "
                 "FROM conversations AS c WHERE c.tenant_id = %s AND c.closed_at IS NULL AND c.agent_id IS NULL "
                 "AND (c.queue_id IS NULL OR c.queue_id IN (SELECT m.queue_id FROM support_queue_members AS m "
                 f"WHERE m.tenant_id = %s AND m.agent_id = %s)){wait_extra} ORDER BY c.created_at DESC, c.id DESC LIMIT %s)")
        args += [T, T, me] + wait_args + [n]
    budget = "/*+ MAX_EXECUTION_TIME(3000) */ " if term else ""
    sql = f"""SELECT {budget}c.id,
      (SELECT COUNT(*) FROM messages AS m WHERE m.tenant_id = c.tenant_id AND m.conversation_id = c.id
         AND m.seq > COALESCE(r.last_read_seq, 0) AND m.author_id <> %s),
      COALESCE(r.last_read_seq, 0), IF(em.conversation_id IS NULL, 'chat', 'email')
    FROM ({pick}) AS pick
    JOIN conversations AS c ON c.tenant_id = pick.tenant_id AND c.id = pick.id
    LEFT JOIN email_conversations AS em ON em.tenant_id = c.tenant_id AND em.conversation_id = c.id
    LEFT JOIN conversation_reads AS r ON r.tenant_id = c.tenant_id AND r.conversation_id = c.id AND r.actor_id = %s
    ORDER BY pick.created_at DESC, pick.id DESC LIMIT %s"""
    return sql, [me] + args + [me, limit + 1]


QUERIES = {
    "agent inbox": inbox(AGENT),
    "agent search, hit": inbox(AGENT, term="退款"),
    "agent search, miss": inbox(AGENT, term="zzzz-none"),
    "requester inbox": inbox(REQUESTER, agent=False),
    "history page": ("SELECT seq, author_id, body, created_at FROM messages WHERE tenant_id = %s "
                     "AND conversation_id = %s AND seq > %s ORDER BY seq LIMIT 50", [T, CONVERSATION, 0]),
    "archive candidates": ("SELECT /*+ INDEX(c conversation_waiting) */ c.tenant_id, c.id, c.closed_at "
                           "FROM conversations AS c WHERE c.closed_at >= '1970-01-01 00:00:01' "
                           "AND c.closed_at < UTC_TIMESTAMP(6) - INTERVAL 90 DAY AND NOT EXISTS (SELECT 1 "
                           "FROM conversation_archives AS a WHERE a.tenant_id = c.tenant_id AND a.conversation_id = c.id) "
                           "ORDER BY c.closed_at LIMIT 100", []),
}

if __name__ == "__main__":
    explain = "-x" in sys.argv
    cur = connect().cursor()
    for name, (sql, args) in QUERIES.items():
        best = None
        for _ in range(3):
            start = time.perf_counter()
            cur.execute(sql, args)
            rows = cur.fetchall()
            elapsed = (time.perf_counter() - start) * 1000
            best = elapsed if best is None else min(best, elapsed)
        print(f"{name:22s} {best:8.2f} ms  rows={len(rows)}")
        if explain:
            cur.execute("EXPLAIN ANALYZE " + sql, args)
            print(cur.fetchone()[0][:3000])

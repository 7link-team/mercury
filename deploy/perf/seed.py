"""Seed a throwaway database with a year of support traffic.

1 tenant, 40 agents, 300 000 requesters, 400 000 conversations over 365 days
and 15 messages each (6 million rows). Run it against an empty database that
`7link-im migrate` has prepared, never against a real one.

    IM_PERF_DSN=root@127.0.0.1:3306/im_perf python seed.py
"""
from common import connect
import time

c = connect(autocommit=True)
cur = c.cursor()
x = cur.execute
x("SET SESSION cte_max_recursion_depth = 2000000")
x("SET SESSION foreign_key_checks = 0, unique_checks = 0")
x("DROP TABLE IF EXISTS seed_nums")
x("CREATE TABLE seed_nums (n INT PRIMARY KEY)")
x("INSERT INTO seed_nums WITH RECURSIVE s(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM s WHERE n < 999999) SELECT n FROM s")
T, Q = 1001, 2001
CONV, MSGS, AGENTS, REQ = 400000, 15, 40, 300000
x("INSERT INTO tenants (id, slug, display_name) VALUES (%s,'perf','Perf')", (T,))
x("INSERT INTO support_queues (tenant_id,id,name) VALUES (%s,%s,'Main')", (T, Q))
x("INSERT INTO actors (tenant_id,id,role) SELECT %s, 10001+n, 'agent' FROM seed_nums WHERE n < %s", (T, AGENTS))
x("INSERT INTO support_queue_members (tenant_id,queue_id,agent_id) SELECT %s,%s,10001+n FROM seed_nums WHERE n < %s", (T, Q, AGENTS))
x("INSERT INTO actors (tenant_id,id,role) SELECT %s, 1000001+n, 'guest' FROM seed_nums WHERE n < %s", (T, REQ))
t = time.time()
step = 50000
for lo in range(0, CONV, step):
    # conversations spread over 365 days, newest last; last 300 open, last 100 unassigned
    x(f"""INSERT INTO conversations (tenant_id,id,requester_id,agent_id,request_key,subject,last_seq,created_at,closed_at,closed_by,queue_id,close_reason)
      SELECT {T}, 5000001+n, 1000001+(n % {REQ}),
        IF(n >= {CONV}-100, NULL, 10001 + (n % {AGENTS})),
        LPAD(HEX(n),36,'0'), CONCAT(ELT(1+(n%5),'订单咨询','Refund request','Pertanyaan penghantaran','账户问题','Invoice'),' ',n),
        {MSGS}, TIMESTAMPADD(SECOND, FLOOR(n*365*86400/{CONV}), UTC_TIMESTAMP(6) - INTERVAL 365 DAY),
        IF(n >= {CONV}-300, NULL, TIMESTAMPADD(SECOND, FLOOR(n*365*86400/{CONV})+1800, UTC_TIMESTAMP(6) - INTERVAL 365 DAY)),
        IF(n >= {CONV}-300, NULL, 10001 + (n % {AGENTS})), {Q}, IF(n >= {CONV}-300, NULL, 'closed')
      FROM seed_nums WHERE n >= {lo} AND n < {lo+step}""")
    x(f"""INSERT INTO messages (tenant_id,conversation_id,seq,author_id,request_key,body,created_at,id)
      SELECT {T}, 5000001+c.n, s.n+1,
        IF(s.n % 2 = 0, 1000001+(c.n % {REQ}), IF(c.n >= {CONV}-100, 1000001+(c.n % {REQ}), 10001+(c.n % {AGENTS}))),
        LPAD(HEX(s.n),36,'0'),
        CONCAT(ELT(1+((c.n+s.n)%8),'您好，我的订单还没有发货，请帮我查一下物流','Hello, where is my parcel? It has been a week','Boleh saya tukar alamat penghantaran?','我想申请退款，商品有质量问题','Thanks, the tracking number is SF',
          '请问优惠券为什么不能用','Your refund has been approved and will arrive in 3 days','Terima kasih atas bantuan anda'),' ', c.n*100+s.n),
        TIMESTAMPADD(SECOND, FLOOR(c.n*365*86400/{CONV}) + s.n*60, UTC_TIMESTAMP(6) - INTERVAL 365 DAY),
        900000000000 + c.n*100 + s.n
      FROM seed_nums c JOIN seed_nums s ON s.n < {MSGS} WHERE c.n >= {lo} AND c.n < {lo+step}""")
    print(lo, round(time.time()-t), flush=True)
x(f"""INSERT INTO conversation_reads (tenant_id,conversation_id,actor_id,last_read_seq)
  SELECT {T}, 5000001+n, 10001+(n % {AGENTS}), IF(n >= {CONV}-1000, 5, {MSGS}) FROM seed_nums WHERE n < {CONV}-100""")
# A fifth of the closed conversations were never answered: unassigned, as
# abandoned waits are. They sit in the waiting index the inbox reads.
x(f"UPDATE conversations SET agent_id = NULL WHERE tenant_id = {T} AND closed_at IS NOT NULL AND id % 5 = 0")
x("DROP TABLE seed_nums")
x("ANALYZE TABLE conversations, messages, conversation_reads")
print("done", round(time.time()-t))

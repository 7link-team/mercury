import json,sys,urllib.request,urllib.error,uuid
B="http://127.0.0.1:18282"
TA,TB=sys.argv[1],sys.argv[2]
def req(m,p,tok=None,body=None,hdr=None,raw=None,ctype="application/json"):
    h={}
    if tok: h["Authorization"]="Bearer "+tok
    data=None
    if raw is not None: data=raw; h["Content-Type"]=ctype
    elif body is not None: data=json.dumps(body).encode(); h["Content-Type"]="application/json"
    if hdr: h.update(hdr)
    r=urllib.request.Request(B+p,data=data,method=m,headers=h)
    try:
        resp=urllib.request.urlopen(r,timeout=10); code=resp.status; hd=dict(resp.headers); b=resp.read()
    except urllib.error.HTTPError as e:
        code=e.code; hd=dict(e.headers); b=e.read()
    try: j=json.loads(b)
    except Exception: j=b[:200]
    return code,hd,j
def show(label,r,keys=()):
    c,h,j=r
    extra={k:h.get(k) for k in keys}
    s=json.dumps(j)[:160] if not isinstance(j,bytes) else repr(j[:80])
    print(f"{label:60s} {c} {extra if keys else ''} {s}")
    return r
k=lambda: uuid.uuid4().hex[:20]
g1=req("POST","/v1/tenants/audit-a/guest-sessions")[2]["token"]
g2=req("POST","/v1/tenants/audit-a/guest-sessions")[2]["token"]
g3=req("POST","/v1/tenants/audit-b/guest-sessions")[2]["token"]
show("guest unknown tenant",req("POST","/v1/tenants/nope-zz/guest-sessions"))
c=show("g1 create conv",req("POST","/v1/conversations",g1,{"request_key":k(),"subject":"hello"}))[2]; cid=c["id"]
show("g1 send msg",req("POST",f"/v1/conversations/{cid}/messages",g1,{"request_key":k(),"body":"<img src=x onerror=alert(1)>"}))
for lab,card in [("js url",{"template":"product","title":"t","url":"javascript:alert(1)"}),
                 ("http url",{"template":"product","title":"t","url":"http://x.example/a"}),
                 ("creds url",{"template":"product","title":"t","url":"https://u:p@x.example/a"}),
                 ("bidi title",{"template":"product","title":"inv‮fdp.exe"}),
                 ("data img",{"template":"product","title":"t","image":"data:image/png;base64,AAAA"}),
                 ("ok",{"template":"product","title":"Shoe","price":"RM 1","url":"https://shop.example/p/1","image":"https://cdn.example/i.png"})]:
    show("g1 card "+lab,req("POST",f"/v1/conversations/{cid}/cards",g1,{"request_key":k(),"card":card}))
show("subject bidi",req("POST","/v1/conversations",g1,{"request_key":k(),"subject":"a‮b"}))
show("ctx javascript url",req("POST","/v1/conversations",g1,{"request_key":k(),"subject":"ctx","context":{"page_url":"javascript:alert(1)"}}))
show("g2 (same tenant) list msgs",req("GET",f"/v1/conversations/{cid}/messages",g2))
show("g2 send",req("POST",f"/v1/conversations/{cid}/messages",g2,{"request_key":k(),"body":"x"}))
show("g2 context",req("GET",f"/v1/conversations/{cid}/context",g2))
show("g2 queue status",req("GET",f"/v1/conversations/{cid}/queue",g2))
show("g2 close",req("POST",f"/v1/conversations/{cid}/close",g2))
show("g2 read mark",req("PUT",f"/v1/conversations/{cid}/read",g2,{"sequence":1}))
show("g3 (other tenant) list msgs",req("GET",f"/v1/conversations/{cid}/messages",g3))
show("agentB list msgs",req("GET",f"/v1/conversations/{cid}/messages",TB))
show("agentB claim",req("POST",f"/v1/conversations/{cid}/claim",TB))
show("agentB ticket",req("POST",f"/v1/conversations/{cid}/ticket",TB,{}))
show("agentA msgs before claim",req("GET",f"/v1/conversations/{cid}/messages",TA))
show("guest claim",req("POST",f"/v1/conversations/{cid}/claim",g1))
show("agentA claim",req("POST",f"/v1/conversations/{cid}/claim",TA))
r=show("agentA msgs after claim",req("GET",f"/v1/conversations/{cid}/messages",TA))
show("agentA context",req("GET",f"/v1/conversations/{cid}/context",TA))
# attachments
up=show("g1 upload html as file",req("POST",f"/v1/conversations/{cid}/attachments?name=evil.html",g1,raw=b"<script>alert(1)</script>",ctype="application/octet-stream",hdr={"Idempotency-Key":k()}))
seq=up[2].get("sequence") if isinstance(up[2],dict) else None
show("g1 upload bidi name",req("POST",f"/v1/conversations/{cid}/attachments?name=inv%E2%80%AEfdp.exe",g1,raw=b"x",ctype="application/octet-stream",hdr={"Idempotency-Key":k()}))
show("g1 upload wrong ctype",req("POST",f"/v1/conversations/{cid}/attachments?name=a.txt",g1,raw=b"x",ctype="text/html",hdr={"Idempotency-Key":k()}))
if seq:
    show("g1 download",req("GET",f"/v1/conversations/{cid}/attachments/{seq}",g1),("Content-Type","Content-Disposition","X-Content-Type-Options","Content-Security-Policy","Cache-Control"))
    show("g2 download",req("GET",f"/v1/conversations/{cid}/attachments/{seq}",g2))
    show("g3 download",req("GET",f"/v1/conversations/{cid}/attachments/{seq}",g3))
    show("agentB download",req("GET",f"/v1/conversations/{cid}/attachments/{seq}",TB))
# role checks
for p in ["/v1/console/live","/v1/console/overview","/v1/console/settings","/v1/console/guest-access","/v1/console/queue-policies","/v1/console/children","/v1/console/trends","/v1/staff","/v1/reports/operations","/v1/realtime/users","/v1/tickets","/v1/queues","/v1/knowledge/articles","/v1/tickets/sla-policy","/v1/routing","/v1/calls"]:
    a=req("GET",p,g1)[0]; b=req("GET",p,TA)[0]
    print(f"  role GET {p:40s} guest={a} agent(non-admin)={b}")
for m,p,body in [("PUT","/v1/console/guest-access",{"open":True}),("POST","/v1/staff/invitations",{"login":"eve.x"}),("POST","/v1/queues",{"name":"q1"}),("PUT","/v1/tickets/sla-policy",{}),("POST","/v1/knowledge/articles",{"title":"t","body":"b"}),("PUT","/v1/console/settings/queue.bot",{"value":"x"}),("POST","/v1/platform-support/sessions",None)]:
    a=req(m,p,g1,body)[0]; b=req(m,p,TA,body)[0]
    print(f"  role {m} {p:40s} guest={a} agent(non-admin)={b}")
show("agent create conversation",req("POST","/v1/conversations",TA,{"request_key":k(),"subject":"x"}))
show("console live other tenant slug",req("GET","/v1/console/live?tenant=audit-b",TA))
# auth
show("no auth",req("GET","/v1/session"),("WWW-Authenticate",))
show("garbage token",req("GET","/v1/session","x"*43))
show("session info cache",req("GET","/v1/session",g1),("Cache-Control",))
# handoff
h=show("handoff create",req("POST","/v1/session/handoffs",g1))[2]
r1=show("handoff redeem 1",req("POST","/v1/session/handoffs/redeem",body={"code":h["code"]}))
show("handoff redeem 2 (replay)",req("POST","/v1/session/handoffs/redeem",body={"code":h["code"]}))
newtok=r1[2]["token"]
show("logout original g1",req("POST","/v1/session/logout",g1))
show("g1 after logout",req("GET","/v1/session",g1))
show("handoff-derived token after original logout",req("GET","/v1/session",newtok))
# setup
show("GET setup",req("GET","/v1/setup"))
show("POST setup wrong code",req("POST","/v1/setup",body={"name":"X","slug":"x-org","login":"admin","password":"a"*12,"code":"AAAAAAAAAAAA"}))
show("POST setup no code",req("POST","/v1/setup",body={"name":"X","slug":"x-org","login":"admin","password":"a"*12}))
# body limit
show("oversized body secured",req("POST",f"/v1/conversations/{cid}/messages",TA,raw=json.dumps({"request_key":"a","body":"x"*40000}).encode()))
# undocumented routes
for p in ["/docs","/openapi.json","/openapi.yaml","/","/v1/mail/inbound/x","/livez","/metrics","/debug/pprof/"]:
    c_,h_,j_=req("GET",p); print(f"  route {p:25s} {c_} {h_.get('Content-Type')}")
# guest conversation quota (10/session/min) -> 429 on a secured op
codes=[req("POST","/v1/conversations",g2,{"request_key":k(),"subject":"q"})[0] for _ in range(12)]
print("  g2 12 creates:",codes)
c_,h_,j_=req("POST","/v1/conversations",g2,{"request_key":k(),"subject":"q"}); print("  13th",c_,h_.get("Retry-After"),j_)

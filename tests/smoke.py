"""Run against an isolated demo stack. Creates two test accounts."""
import json, secrets, os, urllib.request, urllib.error, concurrent.futures
base = os.getenv("BASE_URL", "http://127.0.0.1:8080")
def call(path, body=None, token="", code=200):
    headers = {"Authorization": "Bearer "+token}
    if isinstance(body, dict):
        headers["Content-Type"]="application/json"
        body=json.dumps(body).encode()
    req=urllib.request.Request(base+path, data=body, headers=headers)
    try:
        r=urllib.request.urlopen(req, timeout=20)
    except urllib.error.HTTPError as e:
        r=e
    data=r.read()
    assert r.status==code,(path,r.status,data[:250])
    if path.endswith("export.csv"):
        return data.decode()
    obj=json.loads(data)
    if code>=400:
        assert "error" in obj
    return obj

credentials={"login":"demo_"+secrets.token_hex(5),"password":secrets.token_hex(16)}
assert call("/ping")["status"]=="ok"
call("/api/budgets",code=401)
call("/auth/register",credentials,code=201)
call("/auth/register",credentials,code=409)
token=call("/auth/login",credentials)["token"]
other=call("/auth/register",dict(credentials,login=credentials["login"]+"b"),code=201)["token"]
b="/api/budgets"
t="/api/transactions"
report="/api/reports/summary?from=2026-12-01&to=2026-12-31"
for amount in [200,100]:
    budget={"category":"food","amount":amount}
    call(b,budget,token,201)
    assert call(b,None,token)==call(b,None,token)==[budget]
call(t,{},token,400)
expense=dict(budget,amount=60,date="2026-12-01",description="Lunch")
def spend(_):
    try:
        call(t,expense,token,201)
        return 1
    except AssertionError as e:
        if e.args[0][1]!=409: raise
        return 0
with concurrent.futures.ThreadPoolExecutor(8) as pool:
    assert sum(pool.map(spend,range(8)))==1
assert call(t,None,token)==[expense]
data=b"date,category,amount,description\n2026-12-31,food,40,Dinner\n2026-12-31,food,1,extra\nwrong,food,2,invalid\n2027-01-01,food,90,new\n"
res=call(t+"/import.csv",data,token)
assert res["imported"]==2 and [i["row"] for i in res["errors"]]==[3,4],res
assert "Dinner" in call(t+"/export.csv",None,token)
for _ in range(2):
    v=call(report,None,token)
    assert v=={"total":100,"by_category":{"food":100},"budget_percent":{"food":100}},v
assert call(report,None,other)["total"]==0
assert call(t,None,other)==call(b,None,other)==[]
print("PASS JWT, budgets, concurrent limit, CSV, dates, summary, user isolation")

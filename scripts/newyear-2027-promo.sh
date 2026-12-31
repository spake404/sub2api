#!/usr/bin/env bash
# 仅供主管复核后串行执行。需要 Python 3.10+，无第三方依赖。
# 无参数 dry-run 离线打印方案。联网时指定 NY_ADMIN_URL（以 /api/v1/admin 结尾）、
# NY_ADMIN_API_KEY（x-api-key）或 NY_ADMIN_TOKEN（管理员 Bearer 令牌）和 NY_STATE（持久化快照绝对路径）。
# prepare 提前预置硬时间窗，activate 在北京时间 2027-01-01 00:00 迁移并开放抽奖。
# stop 在北京时间 2027-01-02 00:00 后执行，verify 核实当前阶段。
# rollback 先由服务端原子校验并回退次数。已使用迁入次数时返回 409，保留全部奖品和配置。
# 管理接口之间没有跨请求事务，失败时保留快照并使用相同参数重试。禁止与手工编辑并行。
set -euo pipefail
export PYTHONUTF8=1
if [[ -z "${PYTHON:-}" ]]; then
    PYTHON=python3
    if [[ "${OS:-}" == Windows_NT ]] && command -v python >/dev/null; then
        PYTHON=python
    fi
fi
exec "$PYTHON" - "${1:-dry-run}" <<'PY'
import datetime as dt
import json
import os
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

mode = sys.argv[1]
start = "2027-01-01T00:00:00+08:00"
end = "2027-01-02T00:00:00+08:00"
title = "2027 元旦充值特惠"
window = "北京时间 2027-01-01 00:00（含）至 2027-01-02 00:00（不含），仅元旦当天。"
tiers = [(20,10), (50,12), (100,13), (200,15), (500,17), (1000,20)]
prizes = [(2.27,40), (3.88,35), (6.66,20), (12.88,4), (20.27,1)]
bonus = "充值满 " + "、".join(f"{x} 元赠 {y}%" for x,y in tiers) + "。按充值金额达到的最高档整笔加赠，不足 20 元不加赠。支付宝、链动微信（无 20 元档）、USDT（50 元起）按原渠道限制，可叠加符合条件的优惠券。"
rule = "建单时锁定赠金。活动期内成功到账的在线余额充值，每累计实付本金 50 元送 1 次抽奖。按用券后实付人民币计算，不含赠金、券抵扣、手续费、管理员加款和兑换码。充 50 元用 5 元券只计 45 元，再实付 5 元得 1 次。充 1000 元赠 200，仅得 20 次。"
awards = "站内余额奖（USD）为 " + "、".join(f"{x:.2f}（{y}%）" for x,y in prizes) + "，均不限库存。"
transfer = "双十二奖池停抽停发，未抽整次自动迁入元旦池，历史和零头进度保留在原池。到期停止加赠和发放次数，已获得的次数仍可在元旦池抽奖。"
notice = "\n\n".join([
    "**"+title+"**　"+window,
    "满 " + "、".join(f"{x} 元赠 {y}%" for x,y in tiers) +
    "。档间按已达最高档整笔加赠，建单锁定。支付宝、链动微信（无 20 元档）、USDT（50 元起）可叠加适用优惠券。",
    "活动期内成功到账的在线余额充值，券后实付本金每累计 50 元送 1 次。不含赠金、券抵扣、手续费、管理员加款和兑换码。充 50 元用 5 元券只计 45 元，充 1000 元赠 200 仅得 20 次。",
    awards, transfer])
announcement_id = 27
announcement = "\n\n".join([window, bonus, rule, awards, transfer])
config = dict(recharge_bonus_starts_at=start, recharge_bonus_ends_at=end,
              recharge_bonus_notice=notice, recharge_bonus_mode="bonus",
              recharge_bonus_tiers=[dict(min_amount=x,bonus_percent=y) for x,y in tiers])
pool = dict(name=title, mode="cumulative", threshold=50, sort_order=-1,
            credit_basis="paid_principal_cny", grant_starts_at=start, grant_ends_at=end)
wanted = [dict(name=f"{x:.2f} USD 余额",kind="balance",amount=x,weight=y,
               sort_order=i,stock=-1,enabled=True) for i,(x,y) in enumerate(prizes)]
move = dict(from_pool_id=1,to_pool_id=3,migration_key="newyear-2027-1-to-3")
base = os.getenv("NY_ADMIN_URL","").rstrip("/")
api_key = os.getenv("NY_ADMIN_API_KEY","")
token = os.getenv("NY_ADMIN_TOKEN","")
statefile = Path(os.getenv("NY_STATE",""))
def check(condition,message):
    if not condition:
        raise SystemExit(message)
def epoch(s):
    return int(dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp())
now = dt.datetime.now(dt.timezone.utc).timestamp()
check(mode in ("dry-run","prepare","activate","verify","stop","rollback"), "操作名无效")
if mode=="dry-run":
    print(notice)
    print("迁移预览",move)
    if not base:
        sys.exit(0)
url = urllib.parse.urlsplit(base)
check((url.scheme=="https" or (url.scheme=="http" and url.hostname in ("127.0.0.1","localhost","::1")))
      and url.path.endswith("/api/v1/admin") and not url.query and not url.fragment and (api_key or token), "请核对管理接口地址及凭据")
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args):
        return None
client = urllib.request.build_opener(NoRedirect())
def api(path,body=None,method=None,key=None):
    headers = {"Content-Type":"application/json"}
    if api_key:
        headers["x-api-key"] = api_key
    else:
        headers["Authorization"] = "Bearer " + token
    if key:
        headers["Idempotency-Key"]="newyear-2027-"+key
    req = urllib.request.Request(base+path,None if body is None else json.dumps(body).encode(),headers,method=method)
    try:
        with client.open(req,timeout=120) as r:
            result = json.load(r)
    except urllib.error.HTTPError as exc:
        try:
            reason = json.loads(exc.read()).get("reason","")
        except ValueError:
            reason = ""
        raise SystemExit(f"{path} HTTP {exc.code} {reason}") from None
    check(result["code"]==0, path+" 操作失败")
    return result.get("data")
def pick(data,keys):
    return {k:data[k] for k in keys}
def getpools():
    return {p["id"]:p for p in api("/lottery/pools")}
def matches(p):
    return all(epoch(p[k])==epoch(v) if k.startswith("grant_") else p[k]==v for k,v in pool.items())
def savepool(pid,data,step):
    return api(f"/lottery/pools/{pid}",data,"PUT",step)
def transfer_tickets(preview=False,reverse=False):
    path = "/lottery/migrations"
    data = dict(move,dry_run=preview)
    if reverse:
        path += "/rollback"
        data["restore_from_draw"]=state["old"]["draw_enabled"]
    result = api(path,data)
    print("次数核验",pick(result,["users","tickets","already_executed","already_rolled_back","dry_run"]))
    return result
def announcement_by_id():
    try:
        item = api(f"/announcements/{announcement_id}")
    except SystemExit as exc:
        if f"/announcements/{announcement_id} HTTP 404" in str(exc):
            return None
        raise
    check(item and item.get("id") == announcement_id, "元旦公告编号不符")
    check(bool((item.get("title") or "").strip()) and bool((item.get("content") or "").strip()), "元旦公告标题或正文为空")
    check(item.get("notify_mode") == "popup", "元旦公告非弹窗模式")
    check(not (item.get("targeting") or {}), "元旦公告非全站受众")
    check(item.get("starts_at") and item.get("ends_at")
          and epoch(item["starts_at"]) == epoch(start)
          and epoch(item["ends_at"]) == epoch(end), "元旦公告排期时间不符")
    data = api("/announcements?page_size=100")
    check(data["total"] <= 100, "站点公告数量超过校验上限，请人工核对")
    dups = [
        a for a in data["items"]
        if a.get("id") != announcement_id
        and a.get("status") == "active"
        and a.get("starts_at") and a.get("ends_at")
        and epoch(a["starts_at"]) == epoch(start)
        and epoch(a["ends_at"]) == epoch(end)
    ]
    check(not dups, "存在同排期重复元旦公告，请先清理")
    return item
def save_state():
    tmp=statefile.with_suffix(statefile.suffix+".tmp")
    tmp.write_text(json.dumps(state,ensure_ascii=False),encoding="utf8")
    tmp.replace(statefile)
def check_prizes(p,create=False):
    for prize in p["prizes"]:
        check(pick(prize,wanted[0]) in wanted,"奖品配置与方案不符")
    check(len({x["name"] for x in p["prizes"]})==len(p["prizes"]),"奖品重复")
    for item in wanted:
        if not any(x["name"]==item["name"] for x in p["prizes"]):
            check(create,"元旦奖品未配齐")
            api("/lottery/pools/3/prizes",item,key="prize-"+str(item["sort_order"]))

pools = getpools()
old,new = pools.get(1),pools.get(3)
check(old and "双十二" in old["name"] and old["credit_basis"]=="credited_usd","原池 #1 与双十二配置不符")
check(not new or matches(new),"目标池 #3 已占用或规则不符")
check(not any(p["name"]==title and p["id"]!=3 for p in pools.values()),"元旦奖池编号不符")
check(api("/lottery/settings")["enabled"],"站点抽奖未启用")
current=pick(api("/payment/config"),config)
ad=announcement_by_id()
if mode=="dry-run":
    if new:
        check_prizes(new)
        transfer_tickets(preview=True)
    else:
        print("目标池尚未创建，请在准备后重新预演实时次数")
    sys.exit(0)

check(statefile.is_absolute(),"NY_STATE 必须是快照文件的绝对路径")
os.umask(0o077)
fields=[*pool,"grant_enabled","draw_enabled"]
if not statefile.exists():
    check(mode=="prepare" and not new and not ad,"找不到对应的原始快照，拒绝覆盖")
    check(now<epoch(start),"已过预置时间，拒绝事后建池")
    check(not old["grant_enabled"] or (old["grant_ends_at"] and epoch(old["grant_ends_at"])<=epoch(start)),
          "旧池仍在发放且会与元旦窗口重叠，请先核对原池截止时间")
    check(not current["recharge_bonus_tiers"] and not current["recharge_bonus_notice"],
          "已有充值优惠或文案，请先核对，拒绝提前覆盖")
    state=dict(base=base,old=pick(old,fields),payment=current,phase="preparing")
    save_state()
else:
    state=json.loads(statefile.read_text(encoding="utf8"))
    check(state["base"]==base,"快照所属实例不匹配")
check(current in (config,state["payment"]),"当前优惠已被其他操作改动，拒绝覆盖")
check(pick(old,pool)==pick(state["old"],pool),"旧池规则已变动，拒绝覆盖")
phase=state["phase"]

if mode=="verify" and phase=="rolled_back":
    check(pick(old,fields)==state["old"] and current==state["payment"],"原池或优惠尚未恢复")
    check((not new or not new["grant_enabled"]) and (not ad or ad["status"]=="archived"),"元旦发放或公告未关闭")
    print("回退核验通过")
    sys.exit(0)

if mode=="prepare":
    check(phase in ("preparing","prepared") and now<epoch(start),"仅可在开始前预置")
    if not new:
        created=api("/lottery/pools",dict(pool,grant_enabled=False,draw_enabled=False),key="create-pool")
        check(created["id"]==3,"新池编号并非 #3，保持停用，请人工核对")
        new=getpools()[3]
    check_prizes(new,True)
    check(not new["draw_enabled"],"元旦池已提前开放抽奖")
    if not new["grant_enabled"]:
        savepool(3,dict(pool,grant_enabled=True,draw_enabled=False),"stage")
    if current!=config:
        api("/payment/config",config,"PUT")
    if not ad:
        ad=api("/announcements",dict(title=title,content=announcement,notify_mode="popup",
               status="active",starts_at=epoch(start),ends_at=epoch(end)))
    check(ad["status"]=="active","定时公告未启用")
    check(pick(api("/payment/config"),config)==config,"优惠写入后核验失败")
    staged=getpools()[3]
    check(matches(staged) and staged["grant_enabled"] and not staged["draw_enabled"],"预置奖池核验失败")
    check_prizes(staged)
    state["phase"]="prepared"
    save_state()
elif mode=="rollback":
    if phase=="rolled_back":
        print("该批次已回退")
        sys.exit(0)
    # activate 请求丢失回执时，用服务端预演区分未执行和已提交，不凭本地阶段猜测。
    if new and phase in ("activating","active","stopped"):
        try:
            preview=transfer_tickets(preview=True,reverse=True)
        except SystemExit as exc:
            if phase!="activating" or not str(exc).endswith("404 LOTTERY_MIGRATION_NOT_FOUND"):
                raise
        else:
            if not preview["already_rolled_back"]:
                transfer_tickets(reverse=True)
    if new:
        # 留下原生充值所得次数及其抽奖入口，不销毁账本。
        savepool(3,dict(pool,grant_enabled=False,draw_enabled=new["draw_enabled"] or new["rule_locked"]),"rollback-new")
    if current==config:
        api("/payment/config",state["payment"],"PUT")
    if ad and ad["status"]!="archived":
        api(f"/announcements/{ad['id']}",dict(status="archived"),"PUT")
    if phase in ("activating","active","stopped") and pick(old,fields)!=state["old"]:
        savepool(1,state["old"],"rollback-old")
    state["phase"]="rolled_back"
    save_state()
else:
    check(new and current==config and ad and ad["status"]=="active","预置配置不完整或被改动")
    check_prizes(new)
    if mode=="activate":
        check(epoch(start)<=now<epoch(end) and phase in ("prepared","activating","active"),"不在切换时段或尚未准备")
        check(new["grant_enabled"],"新池预置发放开关已被关闭")
        state["phase"]="activating"
        save_state()
        transfer_tickets()
        if not new["draw_enabled"]:
            savepool(3,dict(pool,grant_enabled=True,draw_enabled=True),"open")
        live=getpools()
        check(not live[1]["grant_enabled"] and not live[1]["draw_enabled"] and live[3]["draw_enabled"],"迁移后奖池状态核验失败")
        state["phase"]="active"
        save_state()
    elif mode=="stop":
        check(now>=epoch(end) and phase in ("active","stopped"),"尚未到截止时间或未完成迁移")
        check(new["draw_enabled"] and not old["grant_enabled"] and not old["draw_enabled"],"奖池开关异常")
        if new["grant_enabled"]:
            savepool(3,dict(pool,grant_enabled=False,draw_enabled=True),"close-grants")
        stopped=getpools()[3]
        check(not stopped["grant_enabled"] and stopped["draw_enabled"],"截止开关核验失败")
        state["phase"]="stopped"
        save_state()
    elif mode=="verify":
        check(phase in ("prepared","active","stopped"),"操作尚未完成，请核对快照阶段")
        if phase=="prepared":
            check(now<epoch(start) and new["grant_enabled"] and not new["draw_enabled"],"预置状态异常或已过切换时间")
            transfer_tickets(preview=True)
        else:
            check(not old["grant_enabled"] and not old["draw_enabled"] and new["draw_enabled"],"奖池开关异常")
            check(new["grant_enabled"]==(phase=="active"),"发放开关异常")
            check(transfer_tickets(preview=True)["already_executed"],"未找到已执行批次")
        print("按本机时钟核对活动窗口", "活动中" if epoch(start)<=now<epoch(end) else "窗外")
print("当前阶段",state["phase"])
PY

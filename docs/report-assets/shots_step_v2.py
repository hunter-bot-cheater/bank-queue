# 报告截图重拍：从干净数据开始，按固定剧本构造状态，截图落到 shots2 目录
# 所有登录态走 sessionStorage，与前端实际存储介质一致
import json
import os
import sys
import time
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cdp import Browser

ROOT = os.path.dirname(os.path.abspath(__file__))
SHOTS = os.path.join(ROOT, "shots2")
BASE = "http://localhost:5173"
API = "http://127.0.0.1:8080/api"
WAIT_SECONDS = 70

os.makedirs(SHOTS, exist_ok=True)


def api(method, path, body=None, token=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(API + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(req) as r:
            return json.loads(r.read().decode())
    except urllib.error.HTTPError as e:
        return json.loads(e.read().decode())


def login(username):
    resp = api("POST", "/login", {"username": username, "password": "12345678"})
    return resp["data"]


TOKENS = {}
LOGINS = {}


def token_of(username):
    if username not in TOKENS:
        data = login(username)
        LOGINS[username] = data
        TOKENS[username] = data["access_token"]
    return TOKENS[username]


def take(username, request_id):
    resp = api("POST", "/tickets", {"request_id": request_id}, token_of(username))
    if "data" not in resp:
        # 取号失败时把返回原文打出来，避免后面在字典上继续取值时报看不懂的 KeyError
        raise RuntimeError("take %s failed: %s" % (username, resp))
    return resp


def call(window, username="teller_01"):
    resp = api("POST", "/teller/windows/%d/call" % window, None, token_of(username))
    if "data" not in resp:
        # 窗口 id 写错或队列为空时直接停下，避免后面截图拍到错误状态
        raise RuntimeError("call window %d failed: %s" % (window, resp))
    return resp


def complete(window, username="teller_01"):
    resp = api("POST", "/teller/windows/%d/complete" % window, None, token_of(username))
    if "data" not in resp:
        raise RuntimeError("complete window %d failed: %s" % (window, resp))
    return resp


def auth(b, username):
    # 复用脚本开头登录拿到的双 token，避免短时间内重复打登录接口
    token_of(username)
    data = LOGINS[username]
    js = (
        "sessionStorage.setItem('bank_queue_token', %s);"
        "sessionStorage.setItem('bank_queue_refresh_token', %s);"
        % (json.dumps(data["access_token"]), json.dumps(data["refresh_token"]))
    )
    b.eval(js)


def clear(b):
    b.eval("sessionStorage.clear()")


def shot(b, name):
    path = os.path.join(SHOTS, name)
    b.shot(path)
    print("shot", name)


def click_text(b, text, wait=0.9):
    js = (
        "(function(){var els=[...document.querySelectorAll('button,a,div,span,li')];"
        "var hit=els.find(function(e){return e.children.length===0 && e.textContent.trim()===%s});"
        "if(!hit)return 'missing';hit.scrollIntoView({block:'center'});hit.click();return 'ok';})()"
        % json.dumps(text)
    )
    r = b.eval(js)
    time.sleep(wait)
    return r


def main():
    summary = {}

    # 容量设为 3，后面循环队列与满队列用例都基于这个值
    api("PATCH", "/admin/settings/queue", {"capacity": 3}, token_of("admin_01"))

    # 先只取普通号，等 70 秒再叫号。
    # 叫号是 VIP 严格优先：VIP 队列里有人时，叫到的永远是 VIP，
    # 所以必须先让 A0001 走完，再把 VIP 号放进去。
    a1 = take("cust_01", "rpt-a1")
    print("take", a1["data"]["ticket_no"])
    time.sleep(WAIT_SECONDS)

    # A0001 走 1 号窗口
    call(1)
    complete(1)

    # 再取两个 VIP 号，等 15 秒后分别走 2 号、3 号窗口（窗口 id 是 1、10、11、12）
    v1 = take("vip_01", "rpt-v1")
    v2 = take("vip_02", "rpt-v2")
    print("take vip", v1["data"]["ticket_no"], v2["data"]["ticket_no"])
    time.sleep(15)
    call(10)
    complete(10)
    call(11)
    complete(11)

    # A0002 再走 1 号窗口，队头下标因此推进到 2
    a2 = take("cust_02", "rpt-a2")
    call(1)
    complete(1)

    # A0003 用同一 request_id 连取两次，第二次应幂等返回同一张票
    a3_first = take("cust_03", "rpt-a3")
    a3_again = take("cust_03", "rpt-a3")
    a4 = take("cust_04", "rpt-a4")
    print("idempotent", a3_first["data"]["ticket_no"], a3_again["data"]["ticket_no"])

    # VIP 队列：V0003 先入队，V0004 后入队，稍后由 V0004 插队到队头
    v3 = take("vip_03", "rpt-v3")
    v4 = take("vip_02", "rpt-v4")

    stats = api("GET", "/queue")["data"]
    summary["take"] = {
        "a1": a1["data"]["ticket_no"],
        "a2": a2["data"]["ticket_no"],
        "a3": a3_first["data"]["ticket_no"],
        "a4": a4["data"]["ticket_no"],
        "v1": v1["data"]["ticket_no"],
        "v2": v2["data"]["ticket_no"],
        "v3": v3["data"]["ticket_no"],
        "v4": v4["data"]["ticket_no"],
    }
    summary["before_call"] = {
        "normal": stats["queues"]["normal"]["waiting"],
        "vip": stats["queues"]["vip"]["waiting"],
        "avg": stats["stats"]["avg_wait_seconds"],
        "served": stats["stats"]["served"],
    }

    b = Browser(1440, 900)

    # 1 游客大厅：4 人在等，窗口都空闲
    clear(b)
    b.goto(BASE + "/", 5)
    shot(b, "s01-hall-guest.png")

    # 2 循环队列内部结构：容量 3，普通队列 head=2 绕回
    b.eval("document.querySelectorAll('.el-collapse-item__header')[1].click()")
    time.sleep(1.2)
    b.eval("document.querySelectorAll('.el-collapse-item')[1].scrollIntoView({block:'center'})")
    time.sleep(0.8)
    shot(b, "s03-ring.png")
    summary["ring"] = b.eval(
        "Array.from(document.querySelectorAll('.ring')).map(function(r){"
        "return r.innerText.replace(/\\n+/g,' ');}).join(' || ')"
    )

    # 3 客户号票：cust_03 持有 A0003，排在最前
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/", 5)
    shot(b, "s04-ticket.png")
    summary["ticket_card"] = b.eval(
        "document.querySelector('.hero-side').innerText.replace(/\\n+/g,' | ')")

    # 4 VIP 插队：vip_02 持有 V0004，插到队头
    clear(b)
    auth(b, "vip_02")
    b.goto(BASE + "/", 5)
    print("insert", click_text(b, "优先插队", 1.2))
    shot(b, "s05-vip-insert.png")
    summary["insert_card"] = b.eval(
        "document.querySelector('.hero-side').innerText.replace(/\\n+/g,' | ')")

    # 5 柜员叫号：1 号窗口叫到插队后的 V0004
    clear(b)
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("call", click_text(b, "叫号", 1.6))
    shot(b, "s06-teller-call.png")
    summary["call_no"] = b.eval("document.querySelector('.console-num').innerText.trim()")

    # 6 大厅实时同步：叫号板显示 V0004 / 1号窗口，等待人数 3
    clear(b)
    b.goto(BASE + "/", 5)
    shot(b, "s07-hall-busy.png")
    summary["after_call_board"] = b.eval(
        "document.querySelector('.hero-main').innerText.replace(/\\n+/g,' | ')")

    # 7 完成业务
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("complete", click_text(b, "完成", 1.6))
    shot(b, "s08-teller-complete.png")
    summary["complete_history"] = b.eval(
        "document.querySelector('.history').innerText.replace(/\\n+/g,' | ')")

    # 8 窗口历史：1 号窗口此时有 3 条记录，最新在最上面
    clear(b)
    b.goto(BASE + "/", 5)
    b.click(".window-card")
    time.sleep(1.2)
    shot(b, "s02-history.png")
    summary["history"] = b.eval(
        "document.querySelector('.el-dialog__body').innerText.replace(/\\n+/g,' | ')")
    b.eval("document.querySelector('.el-dialog__headerbtn')?.click()")
    time.sleep(0.5)

    # 9 暂停窗口
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("pause", click_text(b, "暂停", 1.6))
    shot(b, "s09-pause.png")

    # 10 管理端容量
    clear(b)
    auth(b, "admin_01")
    b.goto(BASE + "/admin", 5)
    shot(b, "s10-admin-capacity.png")
    summary["admin_capacity"] = b.eval(
        "document.querySelectorAll('.panel')[0].innerText.replace(/\\n+/g,' | ')")

    # 11 窗口删除确认：点 4 号窗口的删除按钮，只截确认框，不真正删除
    b.eval(
        "(function(){var rows=[...document.querySelectorAll('.panel')][2]"
        ".querySelectorAll('.el-table__row');"
        "var hit=[...rows].find(function(r){return r.innerText.indexOf('4号窗口')>=0});"
        "if(!hit)return 'missing';hit.querySelector('button').click();return 'ok';})()"
    )
    time.sleep(1.0)
    shot(b, "s11b-delete-confirm.png")
    summary["delete_dialog"] = b.eval(
        "document.querySelector('.el-message-box') ? "
        "document.querySelector('.el-message-box').innerText.replace(/\\n+/g,' | ') : 'missing'")
    b.eval("document.querySelector('.el-message-box__btns button')?.click()")
    time.sleep(0.6)

    # 12 队列已满：容量降到 2，普通队列已有 2 人，再取号被拒
    api("PATCH", "/admin/settings/queue", {"capacity": 2}, token_of("admin_01"))
    clear(b)
    auth(b, "cust_05")
    b.goto(BASE + "/", 5)
    print("full", click_text(b, "立即取号", 1.0))
    shot(b, "s12-queue-full.png")
    summary["full_message"] = b.eval(
        "document.querySelector('.el-message') ? "
        "document.querySelector('.el-message').innerText.replace(/\\n+/g,' ') : 'missing'")

    # 13 普通客户访问管理端
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/admin", 4)
    shot(b, "s13-no-permission.png")

    # 14 注册页选择管理员：出现邀请口令输入框
    clear(b)
    b.goto(BASE + "/register", 3)
    b.click(".el-select")
    time.sleep(0.8)
    b.eval(
        "[...document.querySelectorAll('.el-select-dropdown__item')].find(function(e){"
        "return e.textContent.trim()==='管理员'})?.click()"
    )
    time.sleep(0.8)
    shot(b, "s14-register.png")

    # 用接口核对等待时长，报告正文里的数字以这里为准
    rows = api("GET", "/admin/tickets?limit=50", None, token_of("admin_01"))["data"]
    waits = {}
    for row in rows:
        if row["ticket_no"] in summary["take"].values():
            waits[row["ticket_no"]] = row["wait_seconds"]
    summary["waits"] = waits
    summary["final_stats"] = api("GET", "/queue")["data"]["stats"]

    b.close()
    with open(os.path.join(ROOT, "reshoot_values.json"), "w", encoding="utf-8") as f:
        json.dump(summary, f, ensure_ascii=False, indent=2)
    print(json.dumps(summary, ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()

# 报告截图第三版：不再先拍整屏再手裁。
# 每次截图前从 DOM 取元素边界，交给 CDP 的 clip 直接按区域出图，2 倍像素更清晰；
# 页面改版后元素挪位也不用再校正像素框，只要选择器还对。
import base64
import json
import os
import sys
import time
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cdp import Browser

ROOT = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(ROOT, "shots3")
BASE = "http://localhost:5173"
API = "http://127.0.0.1:8080/api"
WAIT_SECONDS = 70

os.makedirs(OUT, exist_ok=True)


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


TOKENS = {}
LOGINS = {}


def token_of(username):
    if username not in TOKENS:
        data = api("POST", "/login", {"username": username, "password": "12345678"})["data"]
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


def rect(b, selector):
    """返回元素在页面坐标系里的位置，单位是 CSS 像素。"""
    js = (
        "(function(){var e=document.querySelector(%s);if(!e)return null;"
        "var r=e.getBoundingClientRect();"
        "return [r.left+window.scrollX,r.top+window.scrollY,r.width,r.height]})()"
        % json.dumps(selector)
    )
    return b.eval(js)


def union(rects):
    """把多个矩形合成一个外接矩形，用于同时拍到提示条和卡片。"""
    left = min(r[0] for r in rects)
    top = min(r[1] for r in rects)
    right = max(r[0] + r[2] for r in rects)
    bottom = max(r[1] + r[3] for r in rects)
    return [left, top, right - left, bottom - top]


def shot_rect(b, name, box, pad=10, scale=2):
    """按页面坐标裁剪截图，四周留 pad 像素，scale 为像素倍率。"""
    x = max(box[0] - pad, 0)
    y = max(box[1] - pad, 0)
    w = box[2] + pad * 2
    h = box[3] + pad * 2
    params = {
        "format": "png",
        "captureBeyondViewport": True,
        "clip": {"x": x, "y": y, "width": w, "height": h, "scale": scale},
    }
    r = b.call("Page.captureScreenshot", params)
    path = os.path.join(OUT, name)
    with open(path, "wb") as f:
        f.write(base64.b64decode(r["data"]))
    print("shot", name, int(w), int(h))


def shot_sel(b, name, selector, pad=10, scale=2):
    """按元素自身边界裁剪，选择器找不到时直接报错，避免拍出空白图。"""
    box = rect(b, selector)
    if box is None:
        raise RuntimeError("selector not found: %s" % selector)
    shot_rect(b, name, box, pad, scale)


def shot_union(b, name, selectors, pad=10, scale=2):
    """多个元素一起入镜，例如顶部提示条加右侧卡片。"""
    boxes = []
    for selector in selectors:
        box = rect(b, selector)
        if box is None:
            raise RuntimeError("selector not found: %s" % selector)
        boxes.append(box)
    shot_rect(b, name, union(boxes), pad, scale)


def drop_toast(b):
    """截图前摘掉瞬时提示条。
    提示条固定在页面顶部，整页截图会带上一条绿色或红色的残片。"""
    b.eval("[...document.querySelectorAll('.el-message')].forEach(function(e){e.remove()})")
    time.sleep(0.2)


def lift_toast(b):
    """把顶部提示条下移 60px，并藏掉左侧主卡。
    提示条固定在最顶端，直接连卡片一起取景会把站点头像拍进画面；
    下移后它落在内容区，构图只留提示与右侧卡片。"""
    b.eval("document.querySelector('.hero-main').style.visibility='hidden'")
    time.sleep(0.2)
    b.eval("var m=document.querySelector('.el-message'); if(m){m.style.top='70px'}")
    time.sleep(0.3)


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

    # 1 游客大厅：主卡、两条队列与窗口卡一起入镜，靠两个元素的外接矩形取景
    clear(b)
    b.goto(BASE + "/", 5)
    drop_toast(b)
    shot_union(b, "s01-hall-guest.png", [".hero", ".windows"], pad=8)
    summary["hall_header"] = b.eval(
        "document.querySelector('.hero-main').innerText.replace(/\\n+/g,' | ')")

    # 2 循环队列内部结构：容量 3，两条队列都是 head=2 绕回
    b.eval("document.querySelectorAll('.el-collapse-item__header')[1].click()")
    time.sleep(1.2)
    b.eval("document.querySelectorAll('.el-collapse-item')[1].scrollIntoView({block:'center'})")
    time.sleep(0.8)
    # 折叠面板有两块，第一块是角色说明，只给第二块临时 id，取景才不会带上上块
    b.eval("document.querySelectorAll('.el-collapse-item')[1].id='ring-panel'")
    # 面板整宽 1032px 里有大段空白，长度与 head/tail 标签在最右侧；
    # 只取左侧 430px 的格子区域，插进报告后字才够大，长度数值在正文里说明
    panel = rect(b, "#ring-panel")
    shot_rect(b, "s03-ring.png", [panel[0], panel[1], 430, panel[3]], pad=8)
    summary["ring"] = b.eval(
        "Array.from(document.querySelectorAll('.ring')).map(function(r){"
        "return r.innerText.replace(/\\n+/g,' ');}).join(' || ')")
    b.eval("window.scrollTo(0,0)")
    time.sleep(0.4)

    # 3 客户号票：cust_03 持有 A0003，排在最前
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/", 5)
    shot_sel(b, "s04-ticket.png", ".hero-side", pad=8)
    summary["ticket_card"] = b.eval(
        "document.querySelector('.hero-side').innerText.replace(/\\n+/g,' | ')")

    # 4 VIP 插队：vip_02 持有 V0004，插到队头
    clear(b)
    auth(b, "vip_02")
    b.goto(BASE + "/", 5)
    print("insert", click_text(b, "优先插队", 1.2))
    # 成功提示条在顶部居中、号票卡在右侧，两个元素一起拍才能说明「谁插队成功」
    lift_toast(b)
    shot_union(b, "s05-vip-insert.png", [".el-message", ".hero-side"], pad=8)
    summary["insert_card"] = b.eval(
        "document.querySelector('.hero-side').innerText.replace(/\\n+/g,' | ')")

    # 5 柜员叫号：1 号窗口叫到插队后的 V0004
    clear(b)
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("call", click_text(b, "叫号", 1.6))
    drop_toast(b)
    shot_sel(b, "s06-teller-call.png", ".q-page", pad=8)
    summary["call_no"] = b.eval("document.querySelector('.console-num').innerText.trim()")

    # 6 大厅实时同步：叫号板显示 V0004 / 1号窗口，等待人数 3
    clear(b)
    b.goto(BASE + "/", 5)
    drop_toast(b)
    shot_union(b, "s07-hall-busy.png", [".hero", ".windows"], pad=8)
    summary["after_call_board"] = b.eval(
        "document.querySelector('.hero-main').innerText.replace(/\\n+/g,' | ')")

    # 7 完成业务：窗口回到空闲，历史最新一条变为已结束
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("complete", click_text(b, "完成", 1.6))
    drop_toast(b)
    shot_sel(b, "s08-teller-complete.png", ".q-page", pad=8)
    summary["complete_history"] = b.eval(
        "document.querySelector('.history').innerText.replace(/\\n+/g,' | ')")

    # 8 窗口历史弹窗：1 号窗口此时有 3 条记录，最新在最上面
    clear(b)
    b.goto(BASE + "/", 5)
    b.click(".window-card")
    time.sleep(1.2)
    shot_sel(b, "s02-history.png", ".el-dialog", pad=12)
    summary["history"] = b.eval(
        "document.querySelector('.el-dialog__body').innerText.replace(/\\n+/g,' | ')")
    b.eval("document.querySelector('.el-dialog__headerbtn')?.click()")
    time.sleep(0.5)

    # 9 暂停窗口：空闲窗口暂停成功，状态点与按钮一起入镜
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("pause", click_text(b, "暂停", 1.6))
    drop_toast(b)
    shot_sel(b, "s09-pause.png", ".q-page", pad=8)

    # 10 管理端：概览三个数字与容量面板同框，数字口径与容量一起说明
    clear(b)
    auth(b, "admin_01")
    b.goto(BASE + "/admin", 5)
    drop_toast(b)
    shot_union(b, "s10-admin-capacity.png", [".summary", ".panel"], pad=8)
    summary["admin_capacity"] = b.eval(
        "document.querySelectorAll('.panel')[0].innerText.replace(/\\n+/g,' | ')")
    summary["admin_summary"] = b.eval(
        "document.querySelector('.summary').innerText.replace(/\\n+/g,' | ')")

    # 11 窗口删除确认：点 4 号窗口的删除按钮，只拍确认框，不真正删除
    b.eval(
        "(function(){var rows=[...document.querySelectorAll('.panel')][2]"
        ".querySelectorAll('.el-table__row');"
        "var hit=[...rows].find(function(r){return r.innerText.indexOf('4号窗口')>=0});"
        "if(!hit)return 'missing';hit.querySelector('button').click();return 'ok';})()"
    )
    time.sleep(1.0)
    # 确认框按自身边界取景，不加留白：加留白会带进遮罩后面的表格文字
    shot_sel(b, "s11b-delete-confirm.png", ".el-message-box", pad=0)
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
    lift_toast(b)
    shot_union(b, "s12-queue-full.png", [".el-message", ".hero-side"], pad=8)
    summary["full_message"] = b.eval(
        "document.querySelector('.el-message') ? "
        "document.querySelector('.el-message').innerText.replace(/\\n+/g,' ') : 'missing'")

    # 13 普通客户访问管理端：只剩无权限卡片，页头与页脚都不入镜
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/admin", 4)
    drop_toast(b)
    shot_sel(b, "s13-no-permission.png", ".no-access", pad=10)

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
    shot_sel(b, "s14-register.png", ".auth-card", pad=12)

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

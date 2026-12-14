# 报告截图脚本：状态由接口构造，界面只做必要点击，截图统一 1440x900
import json
import os
import sys
import time
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cdp import Browser

ROOT = os.path.dirname(os.path.abspath(__file__))
SHOTS = os.path.join(ROOT, "shots")
BASE = "http://localhost:5173"
API = "http://127.0.0.1:8080/api"
STATE = json.load(open(os.path.join(ROOT, "state.json"), encoding="utf-8"))
T = STATE["tokens"]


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


def auth(b, name):
    tok = T[name]
    b.eval("localStorage.setItem('bank_queue_token',%s);localStorage.setItem("
           "'bank_queue_refresh_token',%s);" % (json.dumps(tok), json.dumps(tok)))


def clear(b):
    b.eval("localStorage.clear()")


def click_text(b, text, wait=0.9):
    js = ("(function(){var els=[...document.querySelectorAll('button,a,div,span,li')];"
          "var hit=els.find(function(e){return e.children.length===0 && e.textContent.trim()===%s});"
          "if(!hit)return 'missing';hit.scrollIntoView({block:'center'});hit.click();return 'ok';})()"
          % json.dumps(text))
    r = b.eval(js)
    time.sleep(wait)
    return r


def shot(b, name):
    p = b.shot(os.path.join(SHOTS, name))
    print("shot", name, b.eval("document.title"))


def main():
    b = Browser(1440, 900)

    # 补充一张 VIP 号票，插队演示需要
    r = api("POST", "/tickets", {"request_id": "rpt-vip-insert"}, T["vip_02"])
    print("take vip", r.get("data", {}).get("ticket_no"))

    # 1 游客大厅
    clear(b)
    b.goto(BASE + "/", 6)
    shot(b, "s01-hall-guest.png")

    # 2 窗口历史
    b.click(".window-card")
    time.sleep(1.2)
    shot(b, "s02-history.png")
    b.eval("document.querySelector('.el-dialog__headerbtn')?.click()")
    time.sleep(0.6)

    # 3 循环队列可视化
    b.eval("document.querySelectorAll('.el-collapse-item__header')[1].click()")
    time.sleep(1.2)
    b.eval("document.querySelectorAll('.el-collapse-item')[1].scrollIntoView({block:'center'})")
    time.sleep(0.8)
    shot(b, "s03-ring.png")

    # 4 客户号票卡
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/", 5)
    shot(b, "s04-ticket.png")

    # 5 VIP 插队
    clear(b)
    auth(b, "vip_02")
    b.goto(BASE + "/", 5)
    print("insert btn", click_text(b, "优先插队", 1.2))
    shot(b, "s05-vip-insert.png")

    # 6 柜员叫号
    clear(b)
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("call btn", click_text(b, "叫号", 1.6))
    shot(b, "s06-teller-call.png")
    call_no = b.eval("document.querySelector('.console-num')?.innerText")

    # 7 大厅同步忙碌
    clear(b)
    b.goto(BASE + "/", 5)
    shot(b, "s07-hall-busy.png")

    # 8 完成业务
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("complete", click_text(b, "完成", 1.6))
    shot(b, "s08-teller-complete.png")

    # 9 暂停窗口
    print("pause", click_text(b, "暂停", 1.6))
    shot(b, "s09-pause.png")
    print("resume", click_text(b, "恢复", 1.2))

    # 10 管理端容量
    clear(b)
    auth(b, "admin_01")
    b.goto(BASE + "/admin", 5)
    shot(b, "s10-admin-capacity.png")

    # 11 窗口表格：先制造一个忙碌窗口，删除按钮应置灰
    api("POST", "/teller/windows/4/call", None, T["admin_01"])
    b.goto(BASE + "/admin", 4)
    b.eval("[...document.querySelectorAll('.panel-title')].find(function(e){"
           "return e.textContent.indexOf('窗口管理')>=0}).scrollIntoView({block:'start'})")
    time.sleep(0.8)
    shot(b, "s11-admin-windows.png")
    api("POST", "/teller/windows/4/complete", None, T["admin_01"])

    # 12 队列已满
    api("PATCH", "/admin/settings/queue", {"capacity": 3}, T["admin_01"])
    clear(b)
    auth(b, "cust_05")
    b.goto(BASE + "/", 5)
    print("take full", click_text(b, "立即取号", 1.2))
    shot(b, "s12-queue-full.png")

    # 13 普通用户访问管理端
    clear(b)
    auth(b, "cust_03")
    b.goto(BASE + "/admin", 4)
    shot(b, "s13-no-permission.png")

    # 14 注册页角色与口令
    clear(b)
    b.goto(BASE + "/register", 3)
    b.click(".el-select")
    time.sleep(0.8)
    b.eval("[...document.querySelectorAll('.el-select-dropdown__item')].find(function(e){"
           "return e.textContent.trim()==='管理员'})?.click()")
    time.sleep(0.8)
    shot(b, "s14-register.png")

    b.close()
    print("busy no:", call_no)


if __name__ == "__main__":
    main()

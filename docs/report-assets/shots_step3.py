# 补拍：修正后的环形图、客户号票、大厅忙碌、暂停状态、窗口删除确认
import json
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cdp import Browser

ROOT = os.path.dirname(os.path.abspath(__file__))
SHOTS = os.path.join(ROOT, "shots")
BASE = "http://localhost:5173"
STATE = json.load(open(os.path.join(ROOT, "state.json"), encoding="utf-8"))
T = STATE["tokens"]


def auth(b, name):
    tok = T[name]
    b.eval("localStorage.setItem('bank_queue_token',%s);localStorage.setItem("
           "'bank_queue_refresh_token',%s);" % (json.dumps(tok), json.dumps(tok)))


def shot(b, name):
    print(name, b.shot(os.path.join(SHOTS, name)))


def click_text(b, text, wait=1.0):
    js = ("(function(){var els=[...document.querySelectorAll('button,a,div,span,li')];"
          "var hit=els.find(function(e){return e.children.length===0 && e.textContent.trim()===%s});"
          "if(!hit)return 'missing';hit.scrollIntoView({block:'center'});hit.click();return 'ok';})()"
          % json.dumps(text))
    r = b.eval(js)
    time.sleep(wait)
    return r


def main():
    b = Browser(1440, 900)

    b.eval("localStorage.clear()")
    auth(b, "cust_03")
    b.goto(BASE + "/", 8)
    shot(b, "s04-ticket.png")

    b.eval("localStorage.clear()")
    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("call", click_text(b, "叫号", 2.0))

    b.eval("localStorage.clear()")
    b.goto(BASE + "/", 8)
    shot(b, "s07-hall-busy.png")

    auth(b, "teller_01")
    b.goto(BASE + "/teller", 5)
    print("complete", click_text(b, "完成", 1.5))
    b.eval("[...document.querySelectorAll('.window-item')][1].click()")
    time.sleep(1.0)
    print("pause", click_text(b, "暂停", 2.0))
    shot(b, "s09-pause.png")
    print("resume", click_text(b, "恢复", 1.2))

    b.eval("localStorage.clear()")
    b.goto(BASE + "/", 7)
    b.eval("document.querySelectorAll('.el-collapse-item__header')[1].click()")
    time.sleep(1.2)
    b.eval("document.querySelectorAll('.el-collapse-item')[1].scrollIntoView({block:'center'})")
    time.sleep(0.8)
    shot(b, "s03-ring.png")

    auth(b, "admin_01")
    b.goto(BASE + "/admin", 6)
    b.eval("[...document.querySelectorAll('.panel-title')].find(function(e){"
           "return e.textContent.indexOf('窗口管理')>=0}).scrollIntoView({block:'start'})")
    time.sleep(1.0)
    shot(b, "s11-admin-windows.png")
    b.eval("document.querySelectorAll('table')[2].querySelectorAll('button')[1].click()")
    time.sleep(1.2)
    shot(b, "s11b-delete-confirm.png")
    b.close()


if __name__ == "__main__":
    main()

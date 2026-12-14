# 报告截图脚本：所有状态通过接口与页面操作构造，截图直接落到 shots 目录
import json
import os
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cdp import Browser

BASE = "http://localhost:5173"
SHOTS = os.path.join(os.path.dirname(os.path.abspath(__file__)), "shots")
STATE = json.load(open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "state.json"),
                       encoding="utf-8"))
T = STATE["tokens"]


def set_auth(b, name):
    tok = T[name]
    b.eval("localStorage.setItem('bank_queue_token', %s);localStorage.setItem("
           "'bank_queue_refresh_token', %s);" % (json.dumps(tok), json.dumps(tok)))


def clear_auth(b):
    b.eval("localStorage.clear()")


def click_text(b, text, wait=0.8):
    js = (
        "(function(){var els=[...document.querySelectorAll('button,a,div,span,li')];"
        "var hit=els.find(function(e){return e.children.length===0 && e.textContent.trim()===%s});"
        "if(!hit)return 'missing';hit.click();return 'ok';})()" % json.dumps(text)
    )
    r = b.eval(js)
    time.sleep(wait)
    return r


def main():
    b = Browser(1440, 900)
    clear_auth(b)
    b.goto(BASE + "/", 6)
    b.shot(os.path.join(SHOTS, "s01-hall-guest.png"))
    print("s01", b.eval("document.body.innerText.includes('实时')"))

    # 窗口历史
    print("card", b.click(".window-card"))
    time.sleep(1.2)
    b.shot(os.path.join(SHOTS, "s02-history.png"))
    b.eval("document.querySelector('.el-dialog__headerbtn')?.click()")
    time.sleep(0.6)

    # 循环队列可视化
    b.eval("document.querySelectorAll('.el-collapse-item__header')[1].click()")
    time.sleep(1.2)
    b.eval("document.querySelectorAll('.el-collapse-item')[1].scrollIntoView({block:'center'})")
    time.sleep(0.8)
    b.shot(os.path.join(SHOTS, "s03-ring.png"))

    b.close()


if __name__ == "__main__":
    main()

# 验收前自检：登录管理员，打开管理端，确认历史数据真的渲染出来了。
# 只截图到临时目录，不进报告资源，也不改任何数据。
import json
import os
import sys
import urllib.request

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "docs", "report-assets"))
from cdp import Browser

OUT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "docs", "pv")
os.makedirs(OUT, exist_ok=True)
BASE = "http://localhost:5173"


def login(username, password="12345678"):
    data = json.dumps({"username": username, "password": password}).encode()
    req = urllib.request.Request("http://127.0.0.1:8080/api/login", data=data, method="POST")
    req.add_header("Content-Type", "application/json")
    with urllib.request.urlopen(req) as resp:
        body = json.loads(resp.read().decode())
    return body["data"]


def main():
    admin = login("admin_01")
    browser = Browser(width=1600, height=1000)
    try:
        # 直接把登录态写进 sessionStorage，省掉在页面上点表单的时间。
        browser.goto(BASE + "/login", wait=2.0)
        browser.eval(
            "sessionStorage.setItem('bank_queue_token', %s);"
            "sessionStorage.setItem('bank_queue_refresh_token', %s);'ok'"
            % (json.dumps(admin["access_token"]), json.dumps(admin["refresh_token"]))
        )
        browser.goto(BASE + "/admin", wait=3.5)
        browser.shot(os.path.join(OUT, "admin.png"), full=True)
        rows = browser.eval("document.querySelectorAll('.el-table__row').length")
        text = browser.eval("document.body.innerText.slice(0, 400)")
        print("表格行数", rows)
        print(text.replace("\n", " | ")[:400])

        # 大厅与叫号台也要看一眼，确认历史数据在页面上是可读的。
        cust = login("cust_01")
        browser.eval(
            "sessionStorage.setItem('bank_queue_token', %s);"
            "sessionStorage.setItem('bank_queue_refresh_token', %s);'ok'"
            % (json.dumps(cust["access_token"]), json.dumps(cust["refresh_token"]))
        )
        browser.goto(BASE + "/", wait=3.0)
        browser.shot(os.path.join(OUT, "hall.png"), full=True)
        print("大厅", browser.eval("document.body.innerText.slice(0, 200)").replace("\n", " | "))

        teller = login("teller_01")
        browser.eval(
            "sessionStorage.setItem('bank_queue_token', %s);"
            "sessionStorage.setItem('bank_queue_refresh_token', %s);'ok'"
            % (json.dumps(teller["access_token"]), json.dumps(teller["refresh_token"]))
        )
        browser.goto(BASE + "/teller", wait=3.0)
        browser.shot(os.path.join(OUT, "teller.png"), full=True)
        print("叫号台", browser.eval("document.body.innerText.slice(0, 300)").replace("\n", " | "))
    finally:
        browser.close()


if __name__ == "__main__":
    main()

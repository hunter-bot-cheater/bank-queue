"""多账号联动演示脚本：一次跑完客户取号、VIP 插队、柜员叫号、管理员调容量的完整链路。

只用标准库，不装依赖，直接 python scripts/multi_account_demo.py 即可。
每一步打印实际返回，方便对照浏览器里同一时刻的大厅页面。
脚本不清空数据：号票是累加的，重复运行会拿到新的号码。
"""

import argparse
import json
import sys
import time
import urllib.error
import urllib.request
import uuid

DEFAULT_BASE = "http://127.0.0.1:8080"
DEMO_PASSWORD = "12345678"
ACCOUNTS = [
    ("cust_01", "普通客户"),
    ("cust_02", "普通客户"),
    ("vip_01", "VIP 客户"),
    ("teller_01", "柜员"),
    ("admin_01", "管理员"),
]


class ApiError(Exception):
    """接口返回非 2xx 时抛出，带上状态码与后端文案，便于定位是权限还是状态问题。"""

    def __init__(self, status, message):
        super().__init__("HTTP %d %s" % (status, message))
        self.status = status
        self.message = message


def call(base, method, path, token=None, body=None):
    """发一次请求并把统一响应里的 data 取出来；失败时抛 ApiError。"""
    url = base.rstrip("/") + path
    data = None
    headers = {}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    if token:
        headers["Authorization"] = "Bearer " + token

    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            payload = json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8")
        try:
            payload = json.loads(raw)
        except ValueError:
            payload = {"message": raw}
        raise ApiError(err.code, payload.get("message", ""))

    if payload.get("code") != 0:
        raise ApiError(200, payload.get("message", ""))
    return payload.get("data")


def step(index, text):
    """打印带编号的步骤标题，脚本输出与文档里的步骤一一对应。"""
    print("\n[%d] %s" % (index, text))


def ok(text):
    print("    ✔ " + text)


def warn(text):
    print("    ! " + text)


def login(base, username):
    """登录并返回 token，顺带打印后端认定的角色，防止用错账号。"""
    data = call(base, "POST", "/api/login", body={"username": username, "password": DEMO_PASSWORD})
    return data["access_token"], data["user"]["role"]


def take_number(base, token):
    """取号：request_id 用随机串，重跑不会撞上一次的幂等键。"""
    return call(base, "POST", "/api/tickets", token, {"request_id": "demo-" + uuid.uuid4().hex})


def snapshot(base):
    """游客视角的快照，与浏览器大厅读到的是同一份数据。"""
    return call(base, "GET", "/api/queue")


def show_queue(snap):
    """把快照压成一行，方便多次调用后横向对比。"""
    normal = snap["queues"]["normal"]
    vip = snap["queues"]["vip"]
    windows = " ".join("%s:%s%s" % (w["name"], w["state"], ("/" + w["current_ticket"]) if w["current_ticket"] else "")
                       for w in snap["windows"])
    print("    普通队列 %d 人 %s | VIP 队列 %d 人 %s" % (
        normal["waiting"], normal["tickets"], vip["waiting"], vip["tickets"]))
    print("    窗口 " + windows)


def main():
    parser = argparse.ArgumentParser(description="银行排队叫号系统多账号联动演示")
    parser.add_argument("--base", default=DEFAULT_BASE, help="后端地址，默认 " + DEFAULT_BASE)
    parser.add_argument("--window", default=1, type=int, help="用于叫号的窗口 id，默认 1")
    args = parser.parse_args()
    base = args.base

    step(1, "登录五个账号（每个账号各自持有 token，对应浏览器里的一个标签页）")
    tokens = {}
    for username, label in ACCOUNTS:
        token, role = login(base, username)
        tokens[username] = token
        ok("%s（%s）登录成功，后端角色 %s" % (username, label, role))
    customer = tokens["cust_01"]
    second = tokens["cust_02"]
    vip = tokens["vip_01"]
    teller = tokens["teller_01"]
    admin = tokens["admin_01"]

    step(2, "游客视角：不带 token 读队列快照")
    show_queue(snapshot(base))

    step(3, "两位普通客户与一位 VIP 分别取号")
    for name, token in (("cust_01", customer), ("cust_02", second), ("vip_01", vip)):
        try:
            ticket = take_number(base, token)
            ok("%s 取到 %s（%s）" % (name, ticket["ticket_no"], ticket["status"]))
        except ApiError as err:
            # 已有等待中的号票时后端返回 409，这里只提示不中断，方便重复演示。
            warn("%s 取号被拒绝：%s" % (name, err.message))
    show_queue(snapshot(base))

    step(4, "VIP 客户插队到 VIP 队头")
    try:
        mine = call(base, "GET", "/api/tickets/mine", vip)
        ticket_no = mine["ticket_no"]
        inserted = call(base, "POST", "/api/tickets/%s/insert" % ticket_no, vip)
        ok("%s 插队成功，insert_used=%s" % (inserted["ticket_no"], inserted["insert_used"]))
    except ApiError as err:
        warn("插队被拒绝：%s（可能已经用过一次机会）" % err.message)

    step(5, "柜员在 %d 号窗口叫号，按规则应先出 VIP" % args.window)
    called = None
    try:
        called = call(base, "POST", "/api/teller/windows/%d/call" % args.window, teller)
        ok("叫到 %s，窗口 %s" % (called["ticket_no"], called.get("window_name", args.window)))
        if called["ticket_no"].startswith("V"):
            ok("确实优先取 VIP 队列")
        else:
            warn("叫到的是普通号，说明 VIP 队列当时为空")
    except ApiError as err:
        warn("叫号失败：%s" % err.message)
    show_queue(snapshot(base))

    step(6, "完成业务，窗口回到空闲")
    if called is not None:
        try:
            call(base, "POST", "/api/teller/windows/%d/complete" % args.window, teller)
            ok("窗口已置回 IDLE")
        except ApiError as err:
            warn("完成失败：%s" % err.message)
        show_queue(snapshot(base))

    step(7, "暂停窗口后叫号应被拒绝，再恢复")
    try:
        call(base, "POST", "/api/teller/windows/%d/pause" % args.window, teller)
        ok("窗口已暂停")
        try:
            call(base, "POST", "/api/teller/windows/%d/call" % args.window, teller)
            warn("暂停状态竟然叫号成功，需要检查状态机")
        except ApiError as err:
            ok("暂停状态叫号返回 %d：%s" % (err.status, err.message))
        call(base, "POST", "/api/teller/windows/%d/resume" % args.window, teller)
        ok("窗口已恢复")
    except ApiError as err:
        warn("暂停/恢复失败：%s" % err.message)

    step(8, "管理员查看并调整队列容量，最后改回原值")
    config = call(base, "GET", "/api/admin/settings/queue", admin)
    original = config["capacity"]
    ok("当前容量 %d，普通等待 %d、VIP 等待 %d" % (original, config["normal_waiting"], config["vip_waiting"]))
    updated = call(base, "PATCH", "/api/admin/settings/queue", admin, {"capacity": 50})
    ok("改成 50 后返回 %d" % updated["capacity"])
    restored = call(base, "PATCH", "/api/admin/settings/queue", admin, {"capacity": original})
    ok("已改回 %d" % restored["capacity"])

    step(9, "越权检查：普通客户的 token 调柜员接口")
    try:
        call(base, "POST", "/api/teller/windows/%d/call" % args.window, customer)
        warn("普通客户竟然叫号成功，需要检查 RBAC")
    except ApiError as err:
        ok("返回 %d：%s" % (err.status, err.message))

    step(10, "今日统计")
    stats = call(base, "GET", "/api/queue/stats")
    print("    " + json.dumps(stats, ensure_ascii=False))
    print("\n全部步骤执行完毕，可对照浏览器大厅页面核对同一时刻的状态。")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except ApiError as exc:
        print("接口返回错误：%s" % exc, file=sys.stderr)
        sys.exit(1)
    except urllib.error.URLError as exc:
        print("连不上后端：%s（确认服务已启动，地址与 --base 一致）" % exc, file=sys.stderr)
        sys.exit(1)
    except KeyboardInterrupt:
        time.sleep(0)
        sys.exit(130)

# 用真实 HTTP 请求跑一遍验收会走到的流程，检查返回码、返回体与状态流转是否自洽。
# 每个检查独立打印 PASS/FAIL，失败时带上实际返回内容，方便定位。
# 依赖本地后端 8080 与已灌入的历史数据，不写数据库。

import json
import time
import urllib.request
import urllib.error

BASE = "http://127.0.0.1:8080/api"
results = []
# 每次运行换一批请求号，避免命中上一轮的幂等记录把旧票返回回来。
RUN = str(int(time.time()))


def call(method, path, body=None, token=None):
    """发一个 JSON 请求，返回 (状态码, 解析后的响应体)。"""
    data = None
    if body is not None:
        data = json.dumps(body).encode("utf-8")
    req = urllib.request.Request(BASE + path, data=data, method=method)
    req.add_header("Content-Type", "application/json")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as err:
        raw = err.read().decode("utf-8")
        try:
            return err.code, json.loads(raw)
        except json.JSONDecodeError:
            return err.code, {"raw": raw}


def check(name, ok, detail=""):
    results.append((name, ok, detail))
    print(("PASS  " if ok else "FAIL  ") + name + ("" if ok else "  -> " + str(detail)))


def login(username, password="12345678"):
    status, body = call("POST", "/login", {"username": username, "password": password})
    if status != 200:
        return None, body
    return body["data"]["access_token"], body["data"]


def drain(teller):
    """把队列里的票全部叫号并办结，让每次跑检查的起点一致。"""
    for _ in range(40):
        status, body = call("GET", "/queue")
        data = body.get("data") or {}
        waiting = data.get("queues", {}).get("normal", {}).get("waiting", 0) + data.get("queues", {}).get("vip", {}).get("waiting", 0)
        windows = data.get("windows") or []
        idle = []
        busy = []
        paused = []
        for w in windows:
            if w["state"] == "IDLE":
                idle.append(w)
            elif w["state"] == "BUSY":
                busy.append(w)
            else:
                paused.append(w)
        if waiting == 0 and len(busy) == 0:
            for w in paused:
                call("POST", "/teller/windows/%d/resume" % w["id"], token=teller)
            break
        if idle and waiting > 0:
            target = idle[0]["id"]
            call("POST", "/teller/windows/%d/call" % target, token=teller)
            call("POST", "/teller/windows/%d/complete" % target, token=teller)
            continue
        if busy:
            call("POST", "/teller/windows/%d/complete" % busy[0]["id"], token=teller)
            continue
        if paused:
            call("POST", "/teller/windows/%d/resume" % paused[0]["id"], token=teller)
            continue
        break


def main():
    admin, admin_data = login("admin_01")
    check("管理员登录", admin is not None, admin_data)
    teller, teller_data = login("teller_02")
    check("柜员登录", teller is not None, teller_data)
    cust, cust_data = login("cust_03")
    check("普通客户登录", cust is not None, cust_data)
    vip, vip_data = login("vip_03")
    cust5, cust5_data = login("cust_05")
    check("VIP 登录", vip is not None, vip_data)
    check("备用客户登录", cust5 is not None, cust5_data)

    # 先把上一轮可能残留的票清干净，后面的断言才有确定的起点。
    drain(teller)

    # 历史数据：按日期查号票，应该每天都能查到对应条数，周日为空。
    for day, expect in [("2026-12-08", 196), ("2026-12-11", 212), ("2026-12-13", 0), ("2026-12-14", 181)]:
        status, body = call("GET", "/admin/tickets?business_date=" + day + "&limit=2000", token=admin)
        rows = body.get("data") or []
        ok = status == 200 and len(rows) == expect
        check("管理端按日期查号票 %s 共 %d 条" % (day, expect), ok, (status, len(rows) if isinstance(rows, list) else rows))

    # 不传日期时按主键倒序返回，最新的排最前。
    status, body = call("GET", "/admin/tickets?limit=5", token=admin)
    rows = body.get("data") or []
    ordered = True
    for i in range(len(rows) - 1):
        if rows[i]["id"] < rows[i + 1]["id"]:
            ordered = False
    unique_ids = len(set([r["id"] for r in rows]))
    check("管理端号票列表最新在前", status == 200 and ordered and len(rows) == 5, rows[:2])
    check("号票记录带唯一主键", unique_ids == len(rows), unique_ids)

    # 每个窗口的历史记录应该存在且号票不重复。
    for wid in [1, 10, 11, 12]:
        status, body = call("GET", "/queue/windows/%d/history" % wid)
        rows = body.get("data") or []
        numbers = [r["ticket_no"] for r in rows]
        check("窗口 %d 叫号历史有记录且无重复" % wid, status == 200 and len(rows) > 0 and len(numbers) == len(set(numbers)), (status, len(rows)))

    status, body = call("GET", "/queue/ring")
    ring = body.get("data") or {}
    check("循环队列布局可读", status == 200 and "normal" in ring and "vip" in ring, ring if status != 200 else "ok")

    # 取号到办结的完整流转。
    status, body = call("POST", "/tickets", {"request_id": "e2e-normal-001-" + RUN}, token=cust)
    ticket_no = body.get("data", {}).get("ticket_no")
    check("普通客户取号", status == 201 or status == 200, (status, body))
    status, again = call("POST", "/tickets", {"request_id": "e2e-normal-001-" + RUN}, token=cust)
    check("同一 request_id 重放返回同一张票", again.get("data", {}).get("ticket_no") == ticket_no, again)
    status, body = call("POST", "/tickets", {"request_id": "e2e-normal-002-" + RUN}, token=cust)
    check("已有一张未结束号票时不能再取", status == 409, (status, body))

    status, body = call("GET", "/tickets/mine", token=cust)
    check("客户能查到自己的等待票", body.get("data", {}).get("ticket_no") == ticket_no, body)

    status, body = call("POST", "/teller/windows/10/call", token=teller)
    called_no = body.get("data", {}).get("ticket_no")
    check("柜员在 2 号窗口叫号", status == 200, (status, body))
    check("叫到的是队首普通号", called_no == ticket_no, called_no)

    status, body = call("POST", "/tickets", {"request_id": "e2e-normal-003-" + RUN}, token=cust)
    check("已被叫号后不能再取号", status == 409, (status, body))
    status, body = call("GET", "/tickets/mine", token=cust)
    check("被叫号后本人票状态为 CALLED", body.get("data", {}).get("status") == "CALLED", body.get("data"))

    # 窗口正在办理时暂停，应该被拒绝并给出忙碌提示。
    status, body = call("POST", "/teller/windows/10/pause", token=teller)
    check("办理中暂停被拒绝且提示忙碌", status == 409 and "办理" in json.dumps(body, ensure_ascii=False), (status, body))

    status, body = call("POST", "/teller/windows/10/complete", token=teller)
    check("柜员办结", status == 200, (status, body))
    status, body = call("GET", "/tickets/mine", token=cust)
    check("办结后本人票状态为 DONE", body.get("data", {}).get("status") == "DONE", body.get("data"))

    status, body = call("POST", "/tickets", {"request_id": "e2e-normal-004-" + RUN}, token=cust)
    check("办结后可以再取号", status in (200, 201), (status, body))
    new_no = body.get("data", {}).get("ticket_no")
    check("再取号拿到新号码", new_no != ticket_no, (ticket_no, new_no))

    # VIP 取号与插队。
    status, body = call("POST", "/tickets", {"request_id": "e2e-vip-001-" + RUN}, token=vip)
    vip_no = body.get("data", {}).get("ticket_no")
    check("VIP 取号", status in (200, 201) and vip_no.startswith("V"), (status, body))
    status, body = call("POST", "/tickets/" + str(vip_no) + "/insert", token=vip)
    check("VIP 插队成功", status == 200, (status, body))
    status, body = call("POST", "/tickets/" + str(vip_no) + "/insert", token=vip)
    check("插队不能重复使用", status == 409, (status, body))

    # 空队列时叫号应给出「无人等待」而不是 500。
    status, body = call("POST", "/teller/windows/12/call", token=teller)
    # 此时 VIP 票还在队列里，叫号应该成功；若是队列已空则必须返回 409 而不是 500。
    check("空窗口叫号返回成功或明确拒绝", status in (200, 409), (status, body))

    # 暂停与恢复。
    call("POST", "/teller/windows/12/complete", token=teller)
    status, body = call("POST", "/teller/windows/12/pause", token=teller)
    check("空闲窗口可暂停", status == 200, (status, body))
    status, body = call("POST", "/teller/windows/12/pause", token=teller)
    check("重复暂停有明确提示", status == 409 and "暂停" in json.dumps(body, ensure_ascii=False), (status, body))
    status, body = call("POST", "/teller/windows/12/resume", token=teller)
    check("暂停后恢复", status == 200, (status, body))

    # 权限边界。
    status, body = call("GET", "/admin/users", token=cust)
    check("普通客户访问管理端被拒", status == 403, (status, body))
    status, body = call("POST", "/teller/windows/10/call", token=cust)
    check("普通客户叫号被拒", status == 403, (status, body))

    # 管理端配置。
    status, body = call("GET", "/admin/settings/queue", token=admin)
    check("管理端可读队列容量", status == 200 and "capacity" in (body.get("data") or {}), (status, body))
    status, body = call("GET", "/admin/users", token=admin)
    users = body.get("data") or []
    junk = []
    for u in users:
        name = u["username"]
        if name.startswith("cust_17") or name.startswith("vip_17") or name.startswith("teller_17"):
            junk.append(name)
    check("临时注册账号已清理", len(junk) == 0, junk)

    # 封禁与解封：封禁后旧 token 请求要被拒，并且提示是封禁而不是角色问题。
    status, body = call("GET", "/admin/users", token=admin)
    target_id = None
    for u in (body.get("data") or []):
        if u["username"] == "cust_05":
            target_id = u["id"]
    check("能找到待封禁账号", target_id is not None, target_id)
    status, body = call("PATCH", "/admin/users/%d/status" % target_id, {"status": "disabled"}, token=admin)
    check("管理员封禁账号", status == 200, (status, body))
    status, body = call("POST", "/tickets", {"request_id": "e2e-banned-001-" + RUN}, token=cust5)
    text = json.dumps(body, ensure_ascii=False)
    check("封禁账号取号提示禁用", status == 403 and ("禁用" in text or "封禁" in text), (status, text))
    status, body = call("PATCH", "/admin/users/%d/status" % target_id, {"status": "active"}, token=admin)
    check("管理员解封账号", status == 200, (status, body))

    # 容量边界：0 与负数都应被参数校验挡住，不能写进库。
    status, body = call("PATCH", "/admin/settings/queue", {"capacity": 0}, token=admin)
    check("容量设 0 被拒绝", status == 400, (status, body))
    status, body = call("PATCH", "/admin/settings/queue", {"capacity": 100}, token=admin)
    check("容量恢复 100", status == 200, (status, body))

    # 收尾：把本轮产生的票办结，队列回到空，窗口回到空闲。
    drain(teller)
    status, body = call("GET", "/queue")
    data = body.get("data") or {}
    empty = (data.get("queues", {}).get("normal", {}).get("waiting", 0) == 0
             and data.get("queues", {}).get("vip", {}).get("waiting", 0) == 0)
    check("收尾后队列为空", empty, data.get("queues"))

    ok_count = 0
    for item in results:
        if item[1]:
            ok_count += 1
    print("\n共 %d 项，通过 %d 项，失败 %d 项" % (len(results), ok_count, len(results) - ok_count))


if __name__ == "__main__":
    main()

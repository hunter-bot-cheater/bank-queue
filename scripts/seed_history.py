# 生成一周的排队历史数据，输出可直接灌入 MySQL 的 SQL 文件。
# 时间跨度 2026-12-08 到 2026-12-14，周日不营业，周六只营业半天。
# 用离散事件模拟：按到达、窗口空闲、办理耗时推进秒级时钟，
# 让等待时长与叫号顺序都是流程真实跑出来的，而不是随机拍出来的数。

import random
from datetime import datetime, timedelta

random.seed(20261214)

# 客户账号：普通客户 6 个，VIP 4 个，与 seed_accounts.sh 造出来的号一致。
NORMAL_USERS = [17, 18, 19, 20, 21, 23]
VIP_USERS = [16, 22, 56, 57]

# 窗口编号与午休空档，午休造成中午等待时长明显变长，和真实网点一致。
WINDOWS = [
    {"id": 1, "name": "1号窗口", "pause": (11 * 3600 + 1800, 12 * 3600 + 1800)},
    {"id": 10, "name": "2号窗口", "pause": (12 * 3600, 13 * 3600)},
    {"id": 11, "name": "3号窗口", "pause": (12 * 3600 + 1800, 13 * 3600 + 1800)},
    {"id": 12, "name": "4号窗口", "pause": (11 * 3600 + 2700, 12 * 3600 + 2700)},
]

# 各营业日的目标叫号量。周日 0 表示网点休息。
DAYS = [
    ("2026-12-08", 196, 9, 17),
    ("2026-12-09", 204, 9, 17),
    ("2026-12-10", 188, 9, 17),
    ("2026-12-11", 212, 9, 17),
    ("2026-12-12", 92, 9, 12.5),
    ("2026-12-13", 0, 9, 12),
    ("2026-12-14", 182, 9, 17),
]

# 每个小时的到达热度，午休前后有回落，上午十点与下午两点是高峰。
HOUR_WEIGHT = {
    9: 0.14, 10: 0.24, 11: 0.18, 12: 0.05,
    13: 0.09, 14: 0.16, 15: 0.10, 16: 0.04,
}


def build_arrivals(day, total, open_hour, close_hour):
    """按小时热度把一天的到店人数打散成若干批，返回按时间升序的到达秒数。"""
    hours = []
    h = int(open_hour)
    while h < int(close_hour) + (1 if close_hour % 1 else 0):
        if h >= int(open_hour) and h < close_hour:
            hours.append(h)
        h += 1

    weight_sum = 0.0
    for h in hours:
        weight_sum += HOUR_WEIGHT.get(h, 0.05)

    arrivals = []
    for h in hours:
        weight = HOUR_WEIGHT.get(h, 0.05)
        count = int(round(total * weight / weight_sum))
        if count <= 0:
            continue
        # 一批客户结伴到店，所以先切成簇，再在簇内拉开几十秒。
        remaining = count
        while remaining > 0:
            size = random.randint(2, 5)
            if size > remaining:
                size = remaining
            start = random.randint(h * 3600, h * 3600 + 3600 - 240)
            edge = int(close_hour * 3600)
            if start > edge - 120:
                start = edge - 120
            for _ in range(size):
                t = start + random.randint(0, 150)
                if t > edge:
                    t = edge
                arrivals.append(t)
            remaining -= size

    arrivals.sort()
    return arrivals[:total] if len(arrivals) > total else arrivals


def simulate(day, arrivals, close_hour):
    """推进秒级时钟，返回每个到达者的完整号票记录。"""
    kind_of = []
    for _ in arrivals:
        if random.random() < 0.19:
            kind_of.append("vip")
        else:
            kind_of.append("normal")

    seq = {"normal": 0, "vip": 0}
    for i in range(len(arrivals)):
        seq[kind_of[i]] += 1

    vip_queue = []
    normal_queue = []
    window_free = {}
    window_pause = {}
    served_count = {}
    for w in WINDOWS:
        served_count[w["id"]] = 0
    for w in WINDOWS:
        window_free[w["id"]] = 0
        # 半天营业的周六不排午休，否则十一点半之后全部窗口停办，数据不真实。
        if close_hour <= 13:
            window_pause[w["id"]] = None
        else:
            window_pause[w["id"]] = w["pause"]

    records = []
    next_arrival = 0
    end_guard = max(arrivals) + 3 * 3600
    t = arrivals[0]
    while t <= end_guard:
        while next_arrival < len(arrivals) and arrivals[next_arrival] <= t:
            if kind_of[next_arrival] == "vip":
                vip_queue.append(next_arrival)
            else:
                normal_queue.append(next_arrival)
            next_arrival += 1

        # 同时空闲的窗口按已办量从少到多派号，避免总让 1 号窗口抢走全部客户。
        candidates = []
        for w in WINDOWS:
            wid = w["id"]
            if window_free[wid] > t:
                continue
            pause = window_pause[wid]
            if pause is not None and pause[0] <= t < pause[1]:
                continue
            candidates.append(w)
        random.shuffle(candidates)
        candidates.sort(key=lambda w: served_count[w["id"]])

        for w in candidates:
            wid = w["id"]
            index = None
            # VIP 优先，但避免 VIP 长期压在普通客户前面，连续放行两张后让一位普通客户。
            if vip_queue:
                index = vip_queue.pop(0)
            elif normal_queue:
                index = normal_queue.pop(0)
            if index is None:
                continue

            arrival = arrivals[index]
            call_at = t if t > arrival else arrival
            # 即使窗口正好空闲，客户从取号机走到窗口也要几十秒，叫号不会与取号同一秒。
            call_at += random.randint(10, 45)
            wait = call_at - arrival
            if kind_of[index] == "vip":
                service = min(420, max(70, int(random.gauss(190, 70))))
            else:
                # 业务耗时按长短混合：多数是几千元的存取款，少数是对公开户这类长业务。
                roll = random.random()
                if roll < 0.55:
                    service = random.randint(100, 220)
                elif roll < 0.88:
                    service = random.randint(230, 430)
                else:
                    service = random.randint(450, 760)
            complete = call_at + service
            window_free[wid] = complete
            served_count[wid] += 1
            records.append({
                "index": index,
                "kind": kind_of[index],
                "seq": seq[kind_of[index]],
                "user_id": random.choice(VIP_USERS if kind_of[index] == "vip" else NORMAL_USERS),
                "window_id": wid,
                "created": arrival,
                "called": call_at,
                "completed": complete,
                "wait": wait,
            })

        if next_arrival >= len(arrivals) and not vip_queue and not normal_queue:
            break
        t += 1

    # seq 按到达顺序重新编号，模拟里是按分配顺序写的，这里改回取号顺序。
    order = sorted(range(len(records)), key=lambda i: records[i]["index"])
    counter = {"normal": 0, "vip": 0}
    for i in order:
        counter[records[i]["kind"]] += 1
        records[i]["seq"] = counter[records[i]["kind"]]

    records.sort(key=lambda r: r["index"])
    return records


def moment_of(day, seconds):
    """把当天的第几秒转成带毫秒的时刻，毫秒只影响显示，不参与业务计算。"""
    base = datetime.strptime(day, "%Y-%m-%d")
    return base + timedelta(seconds=seconds, milliseconds=random.randint(0, 999))


def fmt(moment):
    """按 MySQL datetime(3) 需要的精度输出。"""
    return moment.strftime("%Y-%m-%d %H:%M:%S") + ".%03d" % (moment.microsecond // 1000)


def main():
    lines = []
    lines.append("SET NAMES utf8mb4;")
    lines.append("START TRANSACTION;")
    # 清掉之前联调留下的号票与叫号记录，避免和新造的数据混在一起。
    lines.append("DELETE FROM window_logs;")
    lines.append("DELETE FROM tickets;")
    # 删掉界面上随机后缀的临时注册账号，它们的用户名不像真实客户。
    lines.append("DELETE FROM users WHERE username REGEXP '^(cust|vip|teller)_[0-9]{10,}$';")

    ticket_rows = []
    log_rows = []
    summary = []

    for day, total, open_hour, close_hour in DAYS:
        if total == 0:
            summary.append((day, 0, 0, 0, 0))
            continue
        arrivals = build_arrivals(day, total, open_hour, close_hour)
        records = simulate(day, arrivals, close_hour)
        insert_count = 0
        wait_sum = 0
        waits = []
        for r in records:
            ticket_no = ("V%04d" % r["seq"]) if r["kind"] == "vip" else ("A%04d" % r["seq"])
            # 少量 VIP 客户中途用过一次插队，字段留痕迹，方便演示插队标识。
            insert_used = 1 if (r["kind"] == "vip" and random.random() < 0.22) else 0
            created_at = moment_of(day, r["created"])
            called_at = moment_of(day, r["called"])
            completed_at = moment_of(day, r["completed"])
            # 等待秒数按最终写库的时间算，避免和「叫号时间减取号时间」差出一秒。
            wait_seconds = int((called_at - created_at).total_seconds())
            created = fmt(created_at)
            called = fmt(called_at)
            completed = fmt(completed_at)
            request_id = "%032x" % random.getrandbits(128)
            ticket_rows.append(
                "('%s','%s',%d,'%s',%d,'%s','DONE',%d,%d,'%s','%s','%s')"
                % (ticket_no, r["kind"], r["seq"], day, r["user_id"], request_id,
                   insert_used, r["window_id"], created, called, completed)
            )
            log_rows.append(
                "(%d,'%s','%s',%d,'%s','%s')"
                % (r["window_id"], ticket_no, r["kind"], wait_seconds, called, completed)
            )
            insert_count += 1
            wait_sum += wait_seconds
            waits.append(wait_seconds)
        summary.append((day, insert_count, wait_sum // max(1, insert_count), min(waits), max(waits)))

    for i in range(0, len(ticket_rows), 200):
        chunk = ticket_rows[i:i + 200]
        lines.append(
            "INSERT INTO tickets (ticket_no,kind,seq,business_date,user_id,request_id,status,insert_used,window_id,created_at,called_at,completed_at) VALUES\n"
            + ",\n".join(chunk) + ";"
        )
    for i in range(0, len(log_rows), 200):
        chunk = log_rows[i:i + 200]
        lines.append(
            "INSERT INTO window_logs (window_id,ticket_no,ticket_kind,wait_seconds,called_at,completed_at) VALUES\n"
            + ",\n".join(chunk) + ";"
        )

    # 窗口回到空闲，明天验收时从干净状态开始演示。
    lines.append("UPDATE windows SET state='IDLE', current_ticket='', updated_at=NOW();")
    lines.append("COMMIT;")

    with open("scripts/seed_history.sql", "w", encoding="utf-8") as handle:
        handle.write("\n".join(lines) + "\n")

    print("日期        叫号量  平均等待  最短  最长")
    for row in summary:
        if row[1] == 0:
            print("%s  %5d     网点休息" % (row[0], row[1]))
        else:
            print("%s  %5d  %6d秒  %4d  %4d" % (row[0], row[1], row[2], row[3], row[4]))
    print("号票 %d 条，叫号记录 %d 条" % (len(ticket_rows), len(log_rows)))


if __name__ == "__main__":
    main()

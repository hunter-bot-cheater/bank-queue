# 生成报告插图：坐标单位直接取厘米，画布按版心宽度出图
# 出图宽度 16.4cm 与正文插入宽度一致，图内字号即为打印字号，不再二次缩小
import os

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.patches import FancyArrowPatch, FancyBboxPatch, Polygon

OUT = os.path.dirname(os.path.abspath(__file__))
# 中文用宋体、西文用 Times New Roman，与正文一致
plt.rcParams["font.family"] = ["Times New Roman", "SimSun"]
plt.rcParams["axes.unicode_minus"] = False

EDGE = "#3a3f47"
FILL = "#eef3fa"
FILL2 = "#e6f4ec"
FILL3 = "#fdf2e3"
FILL4 = "#f2ecfa"
BAD = "#fdecec"
TEXT = "#1c1f24"
GREY = "#555b63"

W = 16.4


def canvas(h):
    fig, ax = plt.subplots(figsize=(W / 2.54, h / 2.54))
    ax.set_xlim(0, W)
    ax.set_ylim(0, h)
    ax.set_aspect("equal")
    ax.axis("off")
    fig.subplots_adjust(0, 0, 1, 1)
    fig.patch.set_facecolor("white")
    return fig, ax


def bx(ax, x, y, w, h, text, fs=10.5, bold=False, fill=FILL, edge=EDGE, lw=1.1, r=0.18):
    """圆角矩形框，x/y 为左下角，单位为厘米"""
    p = FancyBboxPatch((x, y), w, h, boxstyle=f"round,pad=0,rounding_size={r}",
                       linewidth=lw, edgecolor=edge, facecolor=fill, zorder=2)
    ax.add_patch(p)
    ax.text(x + w / 2, y + h / 2, text, ha="center", va="center", fontsize=fs,
            color=TEXT, zorder=3, fontweight="bold" if bold else "normal",
            linespacing=1.35)


def dia(ax, cx, cy, w, h, text, fs=10.5, fill="#fff8e6"):
    """判断框，cx/cy 为中心点"""
    pts = [(cx, cy + h / 2), (cx + w / 2, cy), (cx, cy - h / 2), (cx - w / 2, cy)]
    ax.add_patch(Polygon(pts, closed=True, facecolor=fill, edgecolor=EDGE,
                         linewidth=1.1, zorder=2))
    ax.text(cx, cy, text, ha="center", va="center", fontsize=fs, color=TEXT,
            zorder=3, linespacing=1.3)


def ar(ax, p1, p2, label="", fs=10, rad=0.0, color=EDGE, ls="-", lw=1.1,
       lx=0.0, ly=0.0, lha="left"):
    """箭头，label 为分支上的判断结果，偏移量 lx/ly 以厘米计"""
    a = FancyArrowPatch(p1, p2, arrowstyle="-|>", mutation_scale=11, linewidth=lw,
                        color=color, linestyle=ls, zorder=1,
                        connectionstyle=f"arc3,rad={rad}",
                        shrinkA=0, shrinkB=0)
    ax.add_patch(a)
    if label:
        mx, my = (p1[0] + p2[0]) / 2 + lx, (p1[1] + p2[1]) / 2 + ly
        ax.text(mx, my, label, fontsize=fs, color=GREY, ha=lha, va="center",
                zorder=4, bbox=dict(boxstyle="round,pad=0.15", fc="white", ec="none"))


def poly_arrow(ax, pts, label="", fs=10, lx=0.0, ly=0.0, color=EDGE, lw=1.1):
    """折线箭头：先沿 pts 画线，最后一段带箭头，用于绕开其它图元"""
    for i in range(len(pts) - 2):
        ax.plot([pts[i][0], pts[i + 1][0]], [pts[i][1], pts[i + 1][1]],
                color=color, lw=lw, zorder=1, solid_capstyle="butt")
    a = FancyArrowPatch(pts[-2], pts[-1], arrowstyle="-|>", mutation_scale=11,
                        linewidth=lw, color=color, zorder=1, shrinkA=0, shrinkB=0)
    ax.add_patch(a)
    if label:
        ax.text(pts[0][0] + lx, pts[0][1] + ly, label, fontsize=fs, color=GREY,
                ha="left", va="center", zorder=4,
                bbox=dict(boxstyle="round,pad=0.15", fc="white", ec="none"))


def note(ax, y, text, x=None, fs=10):
    ax.text(x if x is not None else W / 2, y, text, ha="center", va="center",
            fontsize=fs, color=GREY)


def save(fig, name):
    """出图后按非白像素裁掉四周空白，避免插入 Word 时留出多余边距"""
    from PIL import Image, ImageChops
    path = os.path.join(OUT, "figs", name)
    fig.savefig(path, dpi=200, facecolor="white", bbox_inches=None, pad_inches=0)
    plt.close(fig)
    im = Image.open(path).convert("RGB")
    bg = Image.new("RGB", im.size, (255, 255, 255))
    bbox = ImageChops.difference(im, bg).getbbox()
    pad = 24
    box = (max(bbox[0] - pad, 0), max(bbox[1] - pad, 0),
           min(bbox[2] + pad, im.size[0]), min(bbox[3] + pad, im.size[1]))
    im.crop(box).save(path)
    print("saved", name, im.crop(box).size)


def fig_framework():
    fig, ax = canvas(9.7)
    bx(ax, 3.6, 8.2, 9.2, 1.3, "银行窗口排队叫号系统", fs=12, bold=True, fill="#dbe7fb")
    cards = [
        (0.15, 4.65, "客户功能", ["取号（普通 / VIP）", "查看队列与叫号", "VIP 优先插队", "个人号票与提醒"], FILL),
        (8.55, 4.65, "柜员功能", ["指定窗口叫号", "完成业务", "暂停 / 恢复窗口", "最近 10 条历史"], FILL2),
        (0.15, 0.95, "管理功能", ["用户与角色管理", "新增 / 删除窗口", "队列容量调整", "号票查询"], FILL3),
        (8.55, 0.95, "实时与统计", ["WebSocket 推送", "平均等待时长", "今日办理量", "循环队列可视化"], FILL4),
    ]
    for x, y, title, items, fill in cards:
        bx(ax, x, y, 7.7, 3.1, "", fill="white", edge=EDGE, lw=1.1)
        bx(ax, x, y + 2.35, 7.7, 0.75, title, fs=11, bold=True, fill=fill, edge=EDGE, lw=1.1)
        for i, it in enumerate(items):
            ax.text(x + 0.55, y + 1.9 - i * 0.52, "· " + it, ha="left", va="center",
                    fontsize=10.5, color=TEXT)
        ar(ax, (8.2, 8.2), (x + 3.85, y + 3.1), lw=0.9)
    save(fig, "fig1-framework.png")


def fig_arch():
    fig, ax = canvas(9.0)
    layers = [
        (7.1, "表现层", "Vue 3 单页应用　大厅 / 柜员台 / 管理端", "#dbe7fb", "HTTPS 与 JSON"),
        (5.05, "接口层", "Gin 路由　JWT 鉴权 · RBAC 校验 · 令牌桶限流", FILL, "参数校验后调用"),
        (3.0, "业务层", "排队服务　取号 / 叫号 / 完成 / 插队 / 统计 · WebSocket Hub", FILL2, "读写与事务"),
        (0.95, "数据层", "MySQL 8  users / windows / tickets / window_logs　Redis 7  号序 / 容量", FILL3, ""),
    ]
    for y, name, desc, fill, lab in layers:
        bx(ax, 0.15, y, 16.1, 1.55, "", fill=fill, edge=EDGE, lw=1.1)
        ax.text(0.75, y + 0.775, name, ha="left", va="center", fontsize=11,
                color=TEXT, fontweight="bold")
        ax.text(3.55, y + 0.775, desc, ha="left", va="center", fontsize=10.5, color=TEXT)
        if lab:
            ar(ax, (8.2, y), (8.2, y - 0.45), lw=1.0)
            ax.text(8.5, y - 0.22, lab, ha="left", va="center", fontsize=9.5, color=GREY)
    save(fig, "fig2-arch.png")


def fig_ring():
    fig, ax = canvas(6.0)
    n = 8
    w, gap = 1.72, 0.33
    x0, y0 = 0.22, 2.55
    head = 5
    vals = {5: "A012", 6: "A013", 7: "A014"}
    for i in range(n):
        x = x0 + i * (w + gap)
        filled = i in vals
        bx(ax, x, y0, w, 1.4, vals.get(i, ""), fs=11, bold=filled,
           fill="#dbe7fb" if filled else "white",
           edge="#2f6fd0" if filled else "#9aa3ad",
           lw=1.8 if i == head else 1.0, r=0.1)
        ax.text(x + w / 2, y0 - 0.4, str(i), ha="center", va="center", fontsize=10, color=GREY)
    hx = x0 + head * (w + gap) + w / 2
    ax.annotate("head = 5", xy=(hx, y0 + 1.42), xytext=(hx, y0 + 2.05),
                ha="center", va="center", fontsize=10.5, color=TEXT,
                arrowprops=dict(arrowstyle="-|>", color=EDGE, lw=1.1))
    tx = x0 + w / 2
    ax.annotate("tail = (head + size) % 8 = 0", xy=(tx, y0 + 1.42), xytext=(tx + 0.1, y0 + 2.8),
                ha="left", va="center", fontsize=10.5, color=TEXT,
                arrowprops=dict(arrowstyle="-|>", color=EDGE, lw=1.1))
    save(fig, "fig3-ring.png")


def fig_take():
    fig, ax = canvas(14.2)
    cx = 5.7
    bw, bh, dw, dh = 6.0, 1.0, 7.2, 1.2
    nodes = [
        (13.2, "box", "客户点击取号"),
        (11.7, "dia", "已登录且角色为客户"),
        (10.2, "box", "按 request_id 查重"),
        (8.7, "dia", "同一请求已处理"),
        (7.2, "dia", "对应队列已满"),
        (5.7, "box", "Redis INCR 生成号序"),
        (4.2, "box", "入队并写入 tickets 表"),
        (2.7, "box", "返回号票并推送快照"),
    ]
    for c, kind, text in nodes:
        if kind == "box":
            fill = "#dbe7fb" if c > 14 else ("#e6f4ec" if c < 3.5 else "white")
            bx(ax, cx - bw / 2, c - bh / 2, bw, bh, text, fs=10.5,
               bold=(c > 14 or c < 3.5), fill=fill)
        else:
            dia(ax, cx, c, dw, dh, text, fs=10.5)
    for i in range(len(nodes) - 1):
        cur, nxt = nodes[i], nodes[i + 1]
        h_cur = bh if cur[1] == "box" else dh
        h_nxt = bh if nxt[1] == "box" else dh
        ar(ax, (cx, cur[0] - h_cur / 2 - 0.03), (cx, nxt[0] + h_nxt / 2 + 0.03))
    branches = [(11.7, "否", "跳转登录页"),
                (8.7, "是", "直接返回原号票"),
                (7.2, "是", "提示排队人数已满")]
    for c, lab, text in branches:
        bx(ax, 9.7, c - 0.6, 6.5, 1.2, text, fs=10, fill=BAD)
        ar(ax, (cx + dw / 2 + 0.03, c), (9.7, c), lab, lx=-0.45, ly=0.5)
    bx(ax, 9.7, 3.6, 6.5, 1.3, "写库失败\n按逆操作出队并回滚号序", fs=10, fill=BAD)
    ar(ax, (cx + bw / 2 + 0.03, 4.2), (9.7, 4.25), "异常", rad=-0.1, lx=-0.11, ly=0.45)
    save(fig, "fig4-take.png")


def fig_call():
    fig, ax = canvas(15.2)
    cx = 5.7
    bw, bh, dw, dh = 9.4, 1.05, 8.4, 1.3
    # 主链：叫号 → 三个判断 → 合并 → 置忙 → 计时 → 写库 → 推送
    bx(ax, cx - bw / 2, 13.95, bw, bh, "柜员选择窗口并点击叫号", fs=10.5, bold=True,
       fill="#dbe7fb")
    dia(ax, cx, 12.8, dw, dh, "窗口存在且状态空闲")
    dia(ax, cx, 11.1, dw, dh, "VIP 队列非空")
    dia(ax, cx, 9.4, dw, dh, "普通队列非空")
    bx(ax, cx - bw / 2, 5.65, bw, bh, "窗口置 BUSY，记录号码与叫号时间", fs=10.5)
    bx(ax, cx - bw / 2, 4.25, bw, bh, "计算等待时长并累计均值", fs=10.5)
    bx(ax, cx - bw / 2, 2.85, bw, bh, "写 window_logs 与 tickets", fs=10.5)
    bx(ax, cx - bw / 2, 1.45, bw, bh, "推送事件并定向通知本人", fs=10.5, bold=True,
       fill="#e6f4ec")
    # 竖线：判断之间与置忙之后
    ar(ax, (cx, 13.95), (cx, 12.8 + dh / 2 + 0.03))
    ar(ax, (cx, 12.8 - dh / 2 - 0.03), (cx, 11.1 + dh / 2 + 0.03))
    ar(ax, (cx, 11.1 - dh / 2 - 0.03), (cx, 9.4 + dh / 2 + 0.03))
    ar(ax, (cx, 5.65), (cx, 4.25 + bh))
    ar(ax, (cx, 4.25), (cx, 2.85 + bh))
    ar(ax, (cx, 2.85), (cx, 1.45 + bh))
    # 两条取队头支线并排放在同一行，分别汇入置忙框；VIP 支线绕左侧走折线
    bx(ax, 1.2, 7.45, 4.7, 1.05, "取 VIP 队头", fs=10.5)
    bx(ax, 6.5, 7.45, 4.7, 1.05, "取普通队头", fs=10.5)
    poly_arrow(ax, [(cx - dw / 2 - 0.03, 11.1), (0.35, 11.1), (0.35, 8.4), (2.55, 8.4),
                    (2.55, 8.52)], "是", lx=-0.95, ly=0.0)
    poly_arrow(ax, [(cx, 9.4 - dh / 2 - 0.03), (cx, 8.66), (8.85, 8.66), (8.85, 8.52)])
    ar(ax, (3.55, 7.45), (3.55, 6.7))
    ar(ax, (8.85, 7.45), (8.85, 6.7))
    # 两条否分支：窗口不可用、两条队列都空
    bx(ax, 11.0, 12.2, 5.2, 1.2, "返回窗口状态错误", fs=10, fill=BAD)
    ar(ax, (cx + dw / 2 + 0.03, 12.8), (11.0, 12.8), "否", lx=-0.5, ly=0.5)
    bx(ax, 11.0, 8.8, 5.2, 1.2, "提示暂无可叫号票", fs=10, fill=BAD)
    ar(ax, (cx + dw / 2 + 0.03, 9.4), (11.0, 9.4), "否", lx=-0.5, ly=0.5)
    save(fig, "fig5-call.png")


def fig_state():
    fig, ax = canvas(7.0)
    bw, bh = 4.6, 1.4
    # 空闲与忙碌同一行横向迁移，暂停放在空闲正下方纵向迁移，四条箭头互不交叉
    bx(ax, 2.8, 5.0, bw, bh, "空闲 IDLE", fs=11, bold=True, fill=FILL2)
    bx(ax, 10.4, 5.0, bw, bh, "忙碌 BUSY", fs=11, bold=True, fill="#dbe7fb")
    bx(ax, 2.8, 1.6, bw, bh, "暂停 PAUSED", fs=11, bold=True, fill=FILL3)
    ar(ax, (7.4, 6.05), (10.4, 6.05), lw=1.1)
    ax.text(8.9, 6.32, "叫号", ha="center", va="center", fontsize=10.5, color=GREY)
    ar(ax, (10.4, 5.35), (7.4, 5.35), lw=1.1)
    ax.text(8.9, 5.08, "完成业务", ha="center", va="center", fontsize=10.5, color=GREY)
    ar(ax, (4.15, 5.0), (4.15, 3.0), lw=1.1)
    ax.text(4.4, 4.15, "暂停", ha="left", va="center", fontsize=10.5, color=GREY)
    ar(ax, (6.05, 3.0), (6.05, 5.0), lw=1.1)
    ax.text(6.3, 3.55, "恢复", ha="left", va="center", fontsize=10.5, color=GREY)
    save(fig, "fig6-state.png")


if __name__ == "__main__":
    os.makedirs(os.path.join(OUT, "figs"), exist_ok=True)
    fig_framework()
    fig_arch()
    fig_ring()
    fig_take()
    fig_call()
    fig_state()

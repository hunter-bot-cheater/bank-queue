import io
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import docx
import docbuild_offline as D

DOC = r"D:/算法实践周/docs/银行窗口排队叫号系统-实验报告.docx"
SRC = r"D:/算法实践周/internal/queue"


def grab(path, start, end="\n}\n"):
    """从源文件里截取以 start 开头、以 end 结尾的一段，用于原文引用"""
    s = io.open(path, encoding="utf-8").read()
    i = s.index(start)
    j = s.index(end, i) + len(end)
    return s[i:j].rstrip()


def tidy(text):
    """制表符换成四个空格，避免 Word 的制表位把缩进拉得过宽"""
    return text.replace("\t", "    ")


def build(doc):
    ring = tidy("\n\n".join([
        grab(os.path.join(SRC, "ring.go"), "// ringQueue 是定长循环队列"),
        grab(os.path.join(SRC, "ring.go"), "// newRingQueue 创建指定容量"),
        grab(os.path.join(SRC, "ring.go"), "// Size 返回当前排队人数"),
        grab(os.path.join(SRC, "ring.go"), "// Enqueue 把号票追加到队尾"),
        grab(os.path.join(SRC, "ring.go"), "// Dequeue 取出队头"),
        grab(os.path.join(SRC, "ring.go"), "// InsertFront 把号票插到队头"),
        grab(os.path.join(SRC, "ring.go"), "// Remove 按编号删除"),
        grab(os.path.join(SRC, "ring.go"), "// resizeRing 按新容量重建"),
    ]))

    take = tidy(grab(os.path.join(SRC, "service.go"), "func (s *Service) TakeNumber"))
    take = take.replace(
        "func (s *Service) TakeNumber(ctx context.Context, userID uint, role, requestID string) (*TicketView, error) {",
        "func (s *Service) TakeNumber(ctx context.Context, userID uint,\n"
        "    role, requestID string) (*TicketView, error) {",
    )
    call = tidy(grab(os.path.join(SRC, "service.go"), "func (s *Service) Call"))
    complete = tidy(grab(os.path.join(SRC, "service.go"), "func (s *Service) Complete"))
    insert = tidy(grab(os.path.join(SRC, "service.go"), "func (s *Service) Insert("))
    events = tidy(grab(os.path.join(SRC, "events.go"), "// Event 是推送给前端的一条消息", "\n}\n"))

    D.h1(doc, "四、源程序代码")
    D.body(doc, "本节按调用顺序列出与题目要求直接相关的核心代码，取自 internal/queue 包，包含循环队列、取号、叫号、完成业务、VIP 插队与推送事件。")

    D.h2(doc, "4.1 循环队列的实现")
    D.body(doc, "循环队列集中在一个文件里，下面按结构定义、判空判满、入队、出队、队头插入、按编号删除、扩容的顺序列出。")
    D.code(doc, ring)

    D.h2(doc, "4.2 取号")
    D.body(doc, "TakeNumber 在持锁状态下完成幂等判断、角色与容量校验、号序生成、入队、写库与失败回滚。")
    D.code(doc, take)

    D.h2(doc, "4.3 叫号")
    D.body(doc, "Call 先校验窗口状态，再按 VIP 优先取队头，成功后写号票、窗口与历史三张表，并把等待时长定格。写库失败时号票插回原队头。")
    D.code(doc, call)

    D.h2(doc, "4.4 完成业务")
    D.body(doc, "Complete 只处理忙碌窗口，回填结束时间并把窗口置回空闲，失败时按旧记录整体恢复。")
    D.code(doc, complete)

    D.h2(doc, "4.5 VIP 插队")
    D.body(doc, "Insert 先确认号票属于本人、是 VIP、仍在等待且未用过插队机会，然后把号码从原位置摘除并插到队头。失败时按记录的原位置放回。")
    D.code(doc, insert)

    D.h2(doc, "4.6 推送事件")
    D.body(doc, "事件结构包含类型、版本号与数据体。版本号单调递增，客户端据此丢弃旧包。")
    D.code(doc, events)

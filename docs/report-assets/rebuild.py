# 从封面基础文档重建整套报告，顺序执行四个章节构建器后统一保存
import os
import shutil
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import docx
import build1_off
import build2
import build3
import build4

ROOT = os.path.dirname(os.path.abspath(__file__))
BASE = os.path.join(ROOT, "base_cover.docx")
DOC = r"D:/算法实践周/docs/银行窗口排队叫号系统-实验报告.docx"

shutil.copyfile(BASE, DOC)
doc = docx.Document(DOC)
build1_off.build(doc)
build2.build(doc)
build3.build(doc)
build4.build(doc)
doc.save(DOC)
print("rebuild done, paras", len(doc.paragraphs), "tables", len(doc.tables),
      "figures", len(doc.inline_shapes))

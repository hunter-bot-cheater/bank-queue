# 报告排版辅助：统一标题、正文、代码、图注、三线表的格式
import os

from tencent_docx.enum.text import WD_ALIGN_PARAGRAPH
from tencent_docx.shared import Cm, Pt

CN = "宋体"
EN = "Times New Roman"
CODE_EN = "Consolas"


def _font(run, size, bold=False, en=EN, cn=CN):
    run.font.name = en
    run.font.east_asia_name = cn
    run.font.size = Pt(size)
    run.font.bold = bold


def h1(doc, text):
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 14, True)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.space_before = Pt(14)
    pf.space_after = Pt(6)
    pf.keep_with_next = True
    return p


def h2(doc, text):
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 12, True)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.space_before = Pt(8)
    pf.space_after = Pt(3)
    pf.keep_with_next = True
    return p


def body(doc, text, indent=True):
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 12)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.first_line_indent = Pt(24) if indent else Pt(0)
    pf.space_before = Pt(0)
    pf.space_after = Pt(0)
    return p


def code(doc, text):
    # 代码块逐行生成段落，保持原缩进，行距用单倍避免撑开页数
    for line in text.strip("\n").split("\n"):
        p = doc.add_paragraph()
        r = p.add_run(line if line else " ")
        _font(r, 9, False, CODE_EN, CN)
        pf = p.paragraph_format
        pf.alignment = WD_ALIGN_PARAGRAPH.LEFT
        pf.line_spacing = 1.0
        pf.left_indent = Cm(0.6)
        pf.space_before = Pt(0)
        pf.space_after = Pt(0)
        pf.keep_together = True


def caption(doc, text):
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 10.5)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.CENTER
    pf.first_line_indent = Pt(0)
    pf.line_spacing = 1.0
    pf.space_before = Pt(3)
    pf.space_after = Pt(8)
    return p


def picture(doc, path, width_cm=15.4):
    doc.add_picture(path, width=Cm(width_cm))
    p = doc.paragraphs[-1]
    p.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER
    p.paragraph_format.first_line_indent = Pt(0)
    p.paragraph_format.space_before = Pt(6)
    p.paragraph_format.space_after = Pt(2)


def table(doc, header, rows, widths=None, three_line=True, size=10.5):
    t = doc.add_table(rows=1 + len(rows), cols=len(header), style="Table Grid")
    for j, text in enumerate(header):
        c = t.cell(0, j)
        c.text = text
        for p in c.paragraphs:
            p.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER
            for r in p.runs:
                _font(r, size, True)
    for i, row in enumerate(rows, start=1):
        for j, text in enumerate(row):
            c = t.cell(i, j)
            c.text = str(text)
            for p in c.paragraphs:
                p.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER
                for r in p.runs:
                    _font(r, size, False)
    if widths:
        t.autofit = False
        for col, w in zip(t.columns, widths):
            col.width = Cm(w)
    if three_line:
        t.apply_three_line(header_rows=1)
    return t


def spacer(doc, pt=6):
    p = doc.add_paragraph()
    p.paragraph_format.space_before = Pt(0)
    p.paragraph_format.space_after = Pt(0)
    p.paragraph_format.line_spacing = Pt(pt)

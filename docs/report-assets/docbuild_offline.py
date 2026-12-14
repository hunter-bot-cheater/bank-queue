# 离线排版辅助：python-docx 直接写文件，统一标题、正文、代码、图题与三线表格式
from docx import Document
from docx.enum.section import WD_SECTION
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.shared import Cm, Pt, RGBColor

CN = "宋体"
EN = "Times New Roman"
CODE_EN = "Consolas"

# 版心宽度：A4 宽 21cm 减左右各 2cm 页边距
TEXT_W = 17.0
FIG_W = 16.4
TABLE_W = 16.6


def _font(run, size, bold=False, en=EN, cn=CN):
    run.font.name = en
    run.font.size = Pt(size)
    run.font.bold = bold
    run.font.color.rgb = RGBColor(0, 0, 0)
    rPr = run._element.get_or_add_rPr()
    rFonts = rPr.find(qn("w:rFonts"))
    if rFonts is None:
        rFonts = OxmlElement("w:rFonts")
        rPr.append(rFonts)
    rFonts.set(qn("w:eastAsia"), cn)
    rFonts.set(qn("w:ascii"), en)
    rFonts.set(qn("w:hAnsi"), en)


def _shade(p, color):
    pPr = p._p.get_or_add_pPr()
    shd = OxmlElement("w:shd")
    shd.set(qn("w:val"), "clear")
    shd.set(qn("w:color"), "auto")
    shd.set(qn("w:fill"), color)
    pPr.append(shd)


def h1(doc, text, page_break=False):
    """一级标题：14pt 加粗，可选段前分页"""
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 14, True)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.space_before = Pt(12)
    pf.space_after = Pt(6)
    pf.keep_with_next = True
    pf.page_break_before = page_break
    return p


def h2(doc, text):
    """二级标题：12pt 加粗，与后续正文同页"""
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 12, True)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.space_before = Pt(9)
    pf.space_after = Pt(3)
    pf.keep_with_next = True
    return p


def body(doc, text, indent=True):
    """正文：12pt 宋体，1.5 倍行距，首行缩进两个汉字"""
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 12)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.JUSTIFY
    pf.line_spacing = 1.5
    pf.first_line_indent = Pt(24) if indent else Pt(0)
    pf.space_before = Pt(0)
    pf.space_after = Pt(0)
    # 整段不跨页，避免段首或段尾只剩一行落在另一页
    pf.keep_together = True
    return p


def code(doc, text, size=9.5):
    """代码块：逐行成段，保留原缩进，单倍行距并加浅灰底"""
    lines = text.strip("\n").split("\n")
    for i, line in enumerate(lines):
        p = doc.add_paragraph()
        r = p.add_run(line if line else " ")
        _font(r, size, False, CODE_EN, CN)
        pf = p.paragraph_format
        pf.alignment = WD_ALIGN_PARAGRAPH.LEFT
        pf.line_spacing = 1.0
        pf.left_indent = Cm(0.5)
        pf.space_before = Pt(6) if i == 0 else Pt(0)
        pf.space_after = Pt(6) if i == len(lines) - 1 else Pt(0)
        pf.keep_together = True
        _shade(p, "F4F5F7")


def caption(doc, text, above=False):
    """图题与表题：与正文同为 12pt 宋体，居中；表题在表上方并与表同页"""
    p = doc.add_paragraph()
    r = p.add_run(text)
    _font(r, 12)
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.CENTER
    pf.first_line_indent = Pt(0)
    pf.line_spacing = 1.5
    if above:
        pf.space_before = Pt(6)
        pf.space_after = Pt(3)
        pf.keep_with_next = True
    else:
        pf.space_before = Pt(2)
        pf.space_after = Pt(6)
        pf.keep_together = True
    return p


def picture(doc, path, width_cm=FIG_W, max_h_cm=13.0):
    """插图：按版心宽度插入，超高时以高度为准，避免把一页撑破"""
    from PIL import Image
    w_px, h_px = Image.open(path).size
    h_cm = width_cm * h_px / w_px
    if h_cm > max_h_cm:
        doc.add_picture(path, height=Cm(max_h_cm))
    else:
        doc.add_picture(path, width=Cm(width_cm))
    p = doc.paragraphs[-1]
    pf = p.paragraph_format
    pf.alignment = WD_ALIGN_PARAGRAPH.CENTER
    pf.first_line_indent = Pt(0)
    pf.space_before = Pt(6)
    pf.space_after = Pt(0)
    pf.keep_with_next = True


def _border(el, edge, sz, color="000000"):
    b = OxmlElement("w:" + edge)
    b.set(qn("w:val"), "single")
    b.set(qn("w:sz"), str(sz))
    b.set(qn("w:space"), "0")
    b.set(qn("w:color"), color)
    el.append(b)


def _table_borders(t):
    """三线表：整表只留顶线、底线与表头下方的横线，其余框线全部去掉"""
    tblPr = t._tbl.tblPr
    old = tblPr.find(qn("w:tblBorders"))
    if old is not None:
        tblPr.remove(old)
    borders = OxmlElement("w:tblBorders")
    _border(borders, "top", 12)
    _border(borders, "bottom", 12)
    for edge in ("left", "right", "insideH", "insideV"):
        b = OxmlElement("w:" + edge)
        b.set(qn("w:val"), "none")
        b.set(qn("w:sz"), "0")
        b.set(qn("w:space"), "0")
        borders.append(b)
    tblPr.append(borders)


def _cell_borders_clear(cell):
    tcPr = cell._tc.get_or_add_tcPr()
    old = tcPr.find(qn("w:tcBorders"))
    if old is not None:
        tcPr.remove(old)
    b = OxmlElement("w:tcBorders")
    for edge in ("top", "left", "bottom", "right"):
        e = OxmlElement("w:" + edge)
        e.set(qn("w:val"), "nil")
        b.append(e)
    tcPr.append(b)


def _header_rule(cell):
    """表头单元格下加 0.75pt 细横线，构成三线表的第二条线"""
    tcPr = cell._tc.get_or_add_tcPr()
    b = tcPr.find(qn("w:tcBorders"))
    if b is None:
        b = OxmlElement("w:tcBorders")
        tcPr.append(b)
    _border(b, "bottom", 6)


def _repeat_header(row):
    trPr = row._tr.get_or_add_trPr()
    h = OxmlElement("w:tblHeader")
    h.set(qn("w:val"), "true")
    trPr.append(h)


def _table_width(t, cm):
    """固定整表宽度，避免 Word 按内容重新分配列宽"""
    tblPr = t._tbl.tblPr
    old = tblPr.find(qn("w:tblW"))
    if old is not None:
        tblPr.remove(old)
    w = OxmlElement("w:tblW")
    w.set(qn("w:type"), "dxa")
    w.set(qn("w:w"), str(int(cm * 567)))
    tblPr.append(w)


def _no_split(row):
    """禁止行跨页断开，防止一行文字被拆到两页"""
    trPr = row._tr.get_or_add_trPr()
    e = OxmlElement("w:cantSplit")
    e.set(qn("w:val"), "true")
    trPr.append(e)


def _fixed_layout(t):
    tblPr = t._tbl.tblPr
    layout = OxmlElement("w:tblLayout")
    layout.set(qn("w:type"), "fixed")
    tblPr.append(layout)


def table(doc, header, rows, widths, size=10, caption_text=None):
    """三线表：表题在上，首行加粗并跨页重复，列宽按 widths 固定"""
    if caption_text:
        caption(doc, caption_text, above=True)
    t = doc.add_table(rows=1 + len(rows), cols=len(header))
    t.style = "Normal Table"
    t.alignment = WD_TABLE_ALIGNMENT.CENTER
    t.autofit = False
    _fixed_layout(t)
    _table_width(t, sum(widths))
    _table_borders(t)
    for j, text in enumerate(header):
        c = t.cell(0, j)
        c.text = text
        _header_rule(c)
        for p in c.paragraphs:
            p.paragraph_format.alignment = WD_ALIGN_PARAGRAPH.CENTER
            p.paragraph_format.line_spacing = 1.0
            p.paragraph_format.space_before = Pt(2)
            p.paragraph_format.space_after = Pt(2)
            for r in p.runs:
                _font(r, size, True)
    _repeat_header(t.rows[0])
    for i, row in enumerate(rows, start=1):
        for j, text in enumerate(row):
            c = t.cell(i, j)
            c.text = str(text)
            # 长文本列左对齐，避免多行居中后参差
            align = WD_ALIGN_PARAGRAPH.LEFT if len(str(text)) > 16 else WD_ALIGN_PARAGRAPH.CENTER
            for p in c.paragraphs:
                p.paragraph_format.alignment = align
                p.paragraph_format.line_spacing = 1.0
                p.paragraph_format.space_before = Pt(3)
                p.paragraph_format.space_after = Pt(3)
                for r in p.runs:
                    _font(r, size, False)
    for j, w in enumerate(widths):
        t.columns[j].width = Cm(w)
        for row in t.rows:
            row.cells[j].width = Cm(w)
    for row in t.rows:
        _no_split(row)
    # 行数不多的表整体留在同一页，避免只剩一两行被拆到下一页
    if len(rows) <= 8:
        for row in t.rows[:-1]:
            for cell in row.cells:
                for p in cell.paragraphs:
                    p.paragraph_format.keep_with_next = True
    return t

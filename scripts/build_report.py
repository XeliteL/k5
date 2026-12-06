#!/usr/bin/env python3
"""Сборка отчёта из Markdown-глав (docs/report/*.md) в .docx.

Оформление — по СМКО МИРЭА 7.5.1/03.П.69-18 и ГОСТ 7.32-2017 (см. docs/SPEC.md):
A4, поля 30/10/20/20 мм, Times New Roman 14 пт, интервал 1,5, абзацный отступ 1,25 см,
номера страниц внизу по центру, рисунки и таблицы нумеруются в пределах раздела.

Поддерживаемое подмножество Markdown:
  ![Рисунок N — подпись](путь){width=СМ}            Таблица N.M — подпись  + таблица |...|
  1. нумерованный список      - маркированный список      ``` листинг ```
  `код` в строке      [@ключ; @ключ] — ссылки на источники из 95-references.yaml

Запуск: scripts/build_report.sh (создаёт окружение и вызывает этот файл).
Номера страниц в содержании и число страниц в аннотации берутся из файла
docs/report/build/pages.json, который формирует build_report.sh по PDF-версии.
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

import yaml
from docx import Document
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH, WD_LINE_SPACING, WD_TAB_ALIGNMENT, WD_TAB_LEADER
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.shared import Cm, Mm, Pt, RGBColor

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "docs" / "report"
BUILD = SRC / "build"
OUT = BUILD / "Хамидуллин_ИКБО-14-24.docx"

META = {
    "discipline": "Архитектура клиент-серверных приложений",
    "profile": "Разработка программных продуктов и проектирование информационных систем",
    "direction_title": "09.03.04 «Программная инженерия»",
    "direction_task": "Программная инженерия (09.03.04)",
    "topic": "Разработка и обоснование архитектуры клиент-серверного приложения для стримингового сервиса",
    "student": "Хамидуллин Марат Рустамович",
    "student_short": "Хамидуллин М.Р.",
    "group": "ИКБО-14-24",
    "supervisor": "ст. преподаватель Ермаков Сергей Романович",
    "supervisor_task": "Ермаков Сергей Романович, ст. преподаватель",
    "supervisor_short": "Ермаков С.Р.",
    "deadline": "09.12.2026",
    "issued": "«15» сентября 2026 г.",
    "year": "2026",
    "initial_data": (
        "Архитектурные стили и паттерны: микросервисная архитектура, API Gateway, MVC (Model-View-Controller); "
        "Языки моделирования и нотации: UML, ER; технологии и фреймворки: языки программирования: "
        "JavaScript/TypeScript, Sass, Golang, REST (OpenAPI), PostgreSQL; открытое ПО: WebStorm, "
        "Visual Studio Code, draw.io, git, Jenkins, Docker, Kubernetes."
    ),
    "questions": (
        "1. Дать описание предметной области, для которой разрабатывается ПО; 2. Определить и сформировать "
        "перечень функциональных и нефункциональных требований к ПО; 3. Определить и описать ограничения проекта; "
        "4. Провести обзор архитектурных стилей для выбора наиболее подходящей архитектуры; 5. Разработать набор "
        "детализированных диаграмм архитектуры; 6. Изучить и описать популярные паттерны проектирования, которые "
        "можно применить для данного проекта; 7. Обосновать выбор технологий для реализации выбранной архитектуры; "
        "8. Разработать прототип приложения с минимально жизнеспособным набором функций (MVP) и развернуть его "
        "в соответствующей инфраструктуре."
    ),
}

FONT = "Times New Roman"
MONO = "Courier New"
INDENT = Cm(1.25)
TEXT_WIDTH_CM = 17.0

CHAPTERS = [
    "00-annotation.md", "TOC", "01-intro.md", "10-domain.md", "20-architecture.md",
    "30-design.md", "40-patterns.md", "50-technologies.md", "60-prototype.md", "90-conclusion.md",
    "REFERENCES", "99-appendix.md",
]

def set_font(run, name=FONT, size=14, bold=None, italic=None):
    run.font.name = name
    run.font.size = Pt(size)
    run.font.color.rgb = RGBColor(0, 0, 0)
    rpr = run._element.get_or_add_rPr()
    fonts = rpr.find(qn("w:rFonts"))
    if fonts is None:
        fonts = OxmlElement("w:rFonts")
        rpr.append(fonts)
    for attr in ("w:ascii", "w:hAnsi", "w:cs", "w:eastAsia"):
        fonts.set(qn(attr), name)
    if bold is not None:
        run.bold = bold
    if italic is not None:
        run.italic = italic

def fmt(par, align=WD_ALIGN_PARAGRAPH.JUSTIFY, indent=True, spacing=1.5, before=0, after=0, keep_next=False):
    pf = par.paragraph_format
    pf.alignment = align
    pf.first_line_indent = INDENT if indent else Cm(0)
    pf.left_indent = Cm(0)
    pf.space_before = Pt(before)
    pf.space_after = Pt(after)
    pf.line_spacing_rule = WD_LINE_SPACING.MULTIPLE
    pf.line_spacing = spacing
    pf.keep_with_next = keep_next
    pf.widow_control = True
    return par

INLINE = re.compile(r"(`[^`]+`|\*\*[^*]+\*\*)")

def add_inline(par, text, size=14, bold=None):
    """Добавляет текст с поддержкой `кода` и **полужирного**."""
    for chunk in INLINE.split(text):
        if not chunk:
            continue
        if chunk.startswith("`"):
            set_font(par.add_run(chunk[1:-1]), MONO, size - 2 if size > 12 else size - 1, bold)
        elif chunk.startswith("**"):
            set_font(par.add_run(chunk[2:-2]), size=size, bold=True)
        else:
            set_font(par.add_run(chunk), size=size, bold=bold)

def add_field(par, instr):
    run = par.add_run()
    for kind, text in (("begin", None), (None, instr), ("end", None)):
        if kind:
            el = OxmlElement("w:fldChar")
            el.set(qn("w:fldCharType"), kind)
        else:
            el = OxmlElement("w:instrText")
            el.set(qn("xml:space"), "preserve")
            el.text = text
        run._element.append(el)
    set_font(run)
    return run

def set_cell_borders(table):
    tbl_pr = table._tbl.tblPr
    borders = OxmlElement("w:tblBorders")
    for edge in ("top", "left", "bottom", "right", "insideH", "insideV"):
        el = OxmlElement(f"w:{edge}")
        el.set(qn("w:val"), "single")
        el.set(qn("w:sz"), "4")
        el.set(qn("w:space"), "0")
        el.set(qn("w:color"), "000000")
        borders.append(el)
    tbl_pr.append(borders)

def column_widths(rows, total=TEXT_WIDTH_CM):
    """Ширины столбцов в сантиметрах: каждый столбец вмещает своё самое длинное слово,
    оставшееся место делится пропорционально объёму текста."""
    cols = len(rows[0])
    char_cm, pad_cm = 0.235, 0.45
    longest_word = [max(len(w) for r in rows for w in re.split(r"[\s/]+", r[c].replace("`", "")) or [""])
                    for c in range(cols)]
    minimum = [w * char_cm + pad_cm for w in longest_word]
    volume = [min(max(len(r[c]) for r in rows), 60) for c in range(cols)]
    spare = total - sum(minimum)
    if spare <= 0:
        return [m * total / sum(minimum) for m in minimum]
    wanted = [max(v * char_cm + pad_cm - m, 0) for v, m in zip(volume, minimum)]
    scale = min(1.0, spare / sum(wanted)) if sum(wanted) else 0
    widths = [m + w * scale for m, w in zip(minimum, wanted)]
    leftover = total - sum(widths)
    widest = max(range(cols), key=lambda c: volume[c])
    widths[widest] += leftover
    return widths

def plural(n, one, few, many):
    if n % 10 == 1 and n % 100 != 11:
        form = one
    elif 2 <= n % 10 <= 4 and not 12 <= n % 100 <= 14:
        form = few
    else:
        form = many
    return f"{n} {form}"

class Builder:
    def __init__(self, pages: dict):
        self.doc = Document()
        self.pages = pages
        self.headings: list[tuple[int, str]] = []
        self.figures = 0
        self.tables = 0
        self.appendices = 0
        self.cite_order: list[str] = []
        self.table_marks: list[dict] = []
        refs = yaml.safe_load((SRC / "95-references.yaml").read_text(encoding="utf-8"))
        self.accessed = refs["accessed"]
        self.sources: dict[str, str] = refs["sources"]
        self._setup()

    def _setup(self):
        sec = self.doc.sections[0]
        sec.page_width, sec.page_height = Mm(210), Mm(297)
        sec.left_margin, sec.right_margin = Mm(30), Mm(10)
        sec.top_margin, sec.bottom_margin = Mm(20), Mm(20)
        sec.footer_distance = Mm(10)
        sec.different_first_page_header_footer = True

        normal = self.doc.styles["Normal"]
        normal.font.name = FONT
        normal.font.size = Pt(14)
        normal.element.rPr.rFonts.set(qn("w:eastAsia"), FONT)
        normal.element.rPr.rFonts.set(qn("w:cs"), FONT)
        for level in (1, 2):
            st = self.doc.styles[f"Heading {level}"]
            st.font.name = FONT
            st.font.size = Pt(14)
            st.font.bold = True
            st.font.color.rgb = RGBColor(0, 0, 0)
            st.element.rPr.rFonts.set(qn("w:eastAsia"), FONT)
            st.element.rPr.rFonts.set(qn("w:cs"), FONT)
            st.element.rPr.rFonts.set(qn("w:ascii"), FONT)
            st.element.rPr.rFonts.set(qn("w:hAnsi"), FONT)

        footer = sec.footer.paragraphs[0]
        footer.alignment = WD_ALIGN_PARAGRAPH.CENTER
        add_field(footer, "PAGE")

    def cite(self, text: str) -> str:
        def repl(m):
            nums = []
            for key in re.findall(r"@([\w-]+)", m.group(0)):
                if key not in self.sources:
                    raise SystemExit(f"Источник не найден: {key}")
                if key not in self.cite_order:
                    self.cite_order.append(key)
                nums.append(self.cite_order.index(key) + 1)
            return "[" + ", ".join(str(n) for n in sorted(nums)) + "]"

        return re.sub(r"\[@[^\]]+\]", repl, text)

    def para(self, text, **kw):
        par = fmt(self.doc.add_paragraph(), **kw)
        add_inline(par, self.cite(text))
        return par

    def line(self, text="", align=WD_ALIGN_PARAGRAPH.CENTER, bold=None, size=14, spacing=1.0, after=0):
        par = fmt(self.doc.add_paragraph(), align=align, indent=False, spacing=spacing, after=after)
        if text:
            add_inline(par, text, size=size, bold=bold)
        return par

    def heading(self, text, level):
        structural = level == 1 and not text[0].isdigit()
        par = self.doc.add_paragraph(style=f"Heading {level}")
        par.paragraph_format.page_break_before = level == 1
        fmt(par, align=WD_ALIGN_PARAGRAPH.CENTER if structural else WD_ALIGN_PARAGRAPH.LEFT,
            indent=not structural, before=0, after=0, keep_next=True)
        bookmark_id = str(self.heading_ids[text])
        start = OxmlElement("w:bookmarkStart")
        start.set(qn("w:id"), bookmark_id)
        start.set(qn("w:name"), f"section_{bookmark_id}")
        par._p.append(start)
        set_font(par.add_run(text), bold=True)
        end = OxmlElement("w:bookmarkEnd")
        end.set(qn("w:id"), bookmark_id)
        par._p.append(end)
        if text.startswith("ПРИЛОЖЕНИЕ"):
            self.appendices += 1
        self.headings.append((level, text))

    def figure(self, caption, path, width_cm):
        img = (SRC / path).resolve()
        if not img.exists():
            raise SystemExit(f"Нет файла рисунка: {img}")
        par = fmt(self.doc.add_paragraph(), align=WD_ALIGN_PARAGRAPH.CENTER, indent=False, keep_next=True)
        par.add_run().add_picture(str(img), width=Cm(min(width_cm, TEXT_WIDTH_CM)))
        cap = fmt(self.doc.add_paragraph(), align=WD_ALIGN_PARAGRAPH.CENTER, indent=False)
        add_inline(cap, caption)
        self.figures += 1

    def table(self, caption, rows):
        cap = fmt(self.doc.add_paragraph(), align=WD_ALIGN_PARAGRAPH.LEFT, indent=False, keep_next=True)
        add_inline(cap, caption)
        number = caption.split()[1]
        cap.paragraph_format.page_break_before = number in self.pages.get("breaks", [])
        self.table_marks.append({"number": number, "last": rows[-1][0]})
        cols = len(rows[0])
        table = self.doc.add_table(rows=len(rows), cols=cols)
        table.alignment = WD_TABLE_ALIGNMENT.CENTER
        table.autofit = True
        set_cell_borders(table)
        widths = column_widths(rows)
        layout = OxmlElement("w:tblLayout")
        layout.set(qn("w:type"), "fixed")
        table._tbl.tblPr.append(layout)
        keep_together = len(rows) <= 16
        for r, row in enumerate(rows):
            for c, text in enumerate(row):
                cell = table.cell(r, c)
                cell.width = Cm(widths[c])
                par = cell.paragraphs[0]
                numeric = bool(re.fullmatch(r"[\d,.\s–-]+", text))
                fmt(par, align=WD_ALIGN_PARAGRAPH.CENTER if r == 0 or numeric else WD_ALIGN_PARAGRAPH.LEFT,
                    indent=False, keep_next=keep_together and r < len(rows) - 1)
                add_inline(par, self.cite(text), size=12)
        tr_pr = table.rows[0]._tr.get_or_add_trPr()
        header = OxmlElement("w:tblHeader")
        header.set(qn("w:val"), "true")
        tr_pr.append(header)
        for row in table.rows:
            cant = OxmlElement("w:cantSplit")
            cant.set(qn("w:val"), "true")
            row._tr.get_or_add_trPr().append(cant)
        self.tables += 1

    def listing(self, lines):
        for i, text in enumerate(lines):
            par = fmt(self.doc.add_paragraph(), align=WD_ALIGN_PARAGRAPH.LEFT, indent=False, spacing=1.0,
                      before=6 if i == 0 else 0, after=6 if i == len(lines) - 1 else 0)
            set_font(par.add_run(text.replace("\t", "    ") or " "), MONO, 10)

    def markdown(self, name):
        text = (SRC / name).read_text(encoding="utf-8")
        if "{{pages}}" in text:
            text = (text.replace("{{pages}}", plural(self.pages.get("total", 0), "страницу", "страницы", "страниц"))
                    .replace("{{figures}}", plural(self.total_figures, "рисунок", "рисунка", "рисунков"))
                    .replace("{{tables}}", plural(self.total_tables, "таблицу", "таблицы", "таблиц"))
                    .replace("{{sources}}", plural(self.total_sources, "источник", "источника", "источников"))
                    .replace("{{appendices}}", plural(self.total_appendices, "приложение", "приложения", "приложений")))
        lines = text.split("\n")
        i = 0
        after_appendix_heading = False
        while i < len(lines):
            line = lines[i].rstrip()
            if not line:
                i += 1
                continue
            if line.startswith("```"):
                j = i + 1
                while not lines[j].startswith("```"):
                    j += 1
                self.listing(lines[i + 1:j])
                i = j + 1
                continue
            if line.startswith("# "):
                self.heading(line[2:].strip(), 1)
                after_appendix_heading = line[2:].startswith("ПРИЛОЖЕНИЕ")
            elif line.startswith("## "):
                self.heading(line[3:].strip(), 2)
            elif m := re.fullmatch(r"!\[(.+?)\]\((.+?)\)(?:\{width=([\d.]+)\})?", line):
                self.figure(m.group(1), m.group(2), float(m.group(3) or 15))
            elif line.startswith("Таблица ") and i + 2 < len(lines) and lines[i + 2].lstrip().startswith("|"):
                j = i + 2
                rows = []
                while j < len(lines) and lines[j].lstrip().startswith("|"):
                    cells = [c.strip() for c in lines[j].strip().strip("|").split("|")]
                    if not all(re.fullmatch(r":?-+:?", c) for c in cells):
                        rows.append(cells)
                    j += 1
                self.table(line, rows)
                i = j
                continue
            elif m := re.match(r"(\d+)\. (.+)", line):
                self.para(f"{m.group(1)}) {m.group(2)}")
            elif line.startswith("- "):
                self.para("– " + line[2:])
            elif after_appendix_heading:
                self.para(line, align=WD_ALIGN_PARAGRAPH.CENTER, indent=False, after=6)
                after_appendix_heading = False
            else:
                self.para(line)
            i += 1

    def title_page(self):
        m = META
        for text in ("МИНОБРНАУКИ РОССИИ", "Федеральное государственное бюджетное образовательное учреждение",
                     "высшего образования"):
            self.line(text, size=12)
        self.line("«МИРЭА – Российский технологический университет»", bold=True, size=12)
        self.line("РТУ МИРЭА", bold=True, size=16, after=10)
        self.line("Институт информационных технологий (ИТ)")
        self.line("Кафедра инструментального и прикладного программного обеспечения (ИиППО)", after=36)
        self.line("КУРСОВАЯ РАБОТА", bold=True, size=16, after=6)
        left = dict(align=WD_ALIGN_PARAGRAPH.LEFT, spacing=1.15)
        self.line(f"по дисциплине: {m['discipline']}", **left)
        self.line(f"по профилю: {m['profile']}", **left)
        self.line(f"направления профессиональной подготовки: {m['direction_title']}", after=30, **left)
        self.line(f"Тема: {m['topic']}", after=30, **left)
        self.line(f"Студент: {m['student']}", **left)
        self.line(f"Группа: {m['group']}", **left)
        self.line(f"Работа представлена к защите ___________ (дата) _________ / {m['student_short']} /", **left)
        self.line("(подпись и ф.и.о. студента)", align=WD_ALIGN_PARAGRAPH.RIGHT, size=10, after=20)
        self.line(f"Руководитель: {m['supervisor']}", after=10, **left)
        self.line(f"Работа допущена к защите ___________ (дата) _________ / {m['supervisor_short']} /", **left)
        self.line("(подпись и ф.и.о. рук-ля)", align=WD_ALIGN_PARAGRAPH.RIGHT, size=10, after=20)
        self.line("Оценка по итогам защиты: __________", **left)
        self.line("_______________ / ________________________________________ /", **left)
        self.line("_______________ / ________________________________________ /", **left)
        self.line("(подписи, дата, ф.и.о., должность, звание, уч. степень двух преподавателей, принявших защиту)",
                  size=10, after=40)
        self.line(f"Москва {m['year']} г.")

    def task_page(self):
        m = META
        self.line("МИНОБРНАУКИ РОССИИ", size=12).paragraph_format.page_break_before = True
        for text in ("Федеральное государственное бюджетное образовательное учреждение", "высшего образования"):
            self.line(text, size=12)
        self.line("«МИРЭА – Российский технологический университет»", bold=True, size=12)
        self.line("РТУ МИРЭА", bold=True, size=16, after=6)
        self.line("Институт информационных технологий (ИТ)", size=12)
        self.line("Кафедра инструментального и прикладного программного обеспечения (ИиППО)", size=12, after=12)
        self.line("ЗАДАНИЕ", bold=True)
        self.line("на выполнение курсовой работы", bold=True, after=10)
        body = dict(align=WD_ALIGN_PARAGRAPH.JUSTIFY, size=12, spacing=1.0, after=4)
        self.line(f"по дисциплине: {m['discipline']}", **body)
        self.line(f"по профилю: {m['profile']}", **body)
        self.line(f"направления профессиональной подготовки: {m['direction_task']}", **body)
        self.line(f"**Студент:** {m['student']}", **body)
        self.line(f"**Группа:** {m['group']}", **body)
        self.line(f"**Срок представления к защите:** {m['deadline']}", **body)
        self.line(f"**Руководитель:** {m['supervisor_task']}", **body)
        self.line(f"**Тема:** {m['topic']}", **body)
        self.line(f"**Исходные данные:** {m['initial_data']}", **body)
        self.line(f"**Перечень вопросов, подлежащих разработке, и обязательного графического материала:** "
                  f"{m['questions']}", **body)
        self.line("Руководителем произведён инструктаж по технике безопасности, противопожарной технике "
                  "и правилам внутреннего распорядка.", **{**body, "after": 14})
        sign = dict(align=WD_ALIGN_PARAGRAPH.LEFT, size=12, spacing=1.5)
        self.line(f"Зав. кафедрой ИиППО: ___________ / Р. Г. Болбаков /, {m['issued']}", **sign)
        self.line(f"Задание на КР выдал: ___________ / С. Р. Ермаков /, {m['issued']}", **sign)
        self.line(f"Задание на КР получил: ___________ / М. Р. Хамидуллин /, {m['issued']}", **sign)

    def toc(self, entries):
        """Содержание со ссылками на заголовки и номерами страниц из PDF."""
        self.line("СОДЕРЖАНИЕ", bold=True, spacing=1.5).paragraph_format.page_break_before = True
        known = self.pages.get("headings", {})
        for level, text in entries:
            par = fmt(self.doc.add_paragraph(), align=WD_ALIGN_PARAGRAPH.LEFT, indent=False)
            par.paragraph_format.left_indent = Cm(0.6 if level == 2 else 0)
            par.paragraph_format.tab_stops.add_tab_stop(Cm(TEXT_WIDTH_CM), WD_TAB_ALIGNMENT.RIGHT, WD_TAB_LEADER.DOTS)
            link = OxmlElement("w:hyperlink")
            link.set(qn("w:anchor"), f"section_{self.heading_ids[text]}")
            run = par.add_run(f"{text}\t{known.get(text, '')}")
            set_font(run, size=13)
            run.font.color.rgb = RGBColor(0, 0, 0)
            link.append(run._r)
            par._p.append(link)

    def references(self):
        self.heading("СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ", 1)
        unused = [k for k in self.sources if k not in self.cite_order]
        if unused:
            print("ВНИМАНИЕ: источники без ссылок в тексте:", ", ".join(unused), file=sys.stderr)
        for n, key in enumerate(self.cite_order, 1):
            self.para(f"{n} {self.sources[key].format(accessed=self.accessed)}")

def collect_stats():
    """Предварительный проход: число рисунков, таблиц, источников и приложений, список заголовков."""
    figures = tables = appendices = 0
    cited: list[str] = []
    headings: list[tuple[int, str]] = []
    for name in CHAPTERS:
        if name == "TOC":
            continue
        if name == "REFERENCES":
            headings.append((1, "СПИСОК ИСПОЛЬЗОВАННЫХ ИСТОЧНИКОВ"))
            continue
        in_code = False
        for line in (SRC / name).read_text(encoding="utf-8").split("\n"):
            if line.startswith("```"):
                in_code = not in_code
            if in_code:
                continue
            if line.startswith("!["):
                figures += 1
            elif re.match(r"Таблица \d+\.\d+ — ", line):
                tables += 1
            elif line.startswith("# "):
                headings.append((1, line[2:].strip()))
                appendices += line.startswith("# ПРИЛОЖЕНИЕ")
            elif line.startswith("## "):
                headings.append((2, line[3:].strip()))
            for group in re.findall(r"\[@[^\]]+\]", line):
                for key in re.findall(r"@([\w-]+)", group):
                    if key not in cited:
                        cited.append(key)
    return figures, tables, len(cited), appendices, headings

def main():
    BUILD.mkdir(exist_ok=True)
    pages_file = BUILD / "pages.json"
    pages = json.loads(pages_file.read_text(encoding="utf-8")) if pages_file.exists() else {}

    b = Builder(pages)
    b.total_figures, b.total_tables, b.total_sources, b.total_appendices, headings = collect_stats()
    b.heading_ids = {title: index for index, (_, title) in enumerate(headings, start=1)}

    b.title_page()
    b.task_page()
    for name in CHAPTERS:
        if name == "TOC":
            b.toc([h for h in headings if h[1] != "АННОТАЦИЯ"])
        elif name == "REFERENCES":
            b.references()
        else:
            b.markdown(name)

    b.doc.save(OUT)
    (BUILD / "tables.json").write_text(json.dumps(b.table_marks, ensure_ascii=False, indent=1), encoding="utf-8")
    (BUILD / "headings.json").write_text(
        json.dumps([h[1] for h in headings], ensure_ascii=False, indent=1), encoding="utf-8")
    print(f"{OUT.relative_to(ROOT)}: рисунков {b.figures}, таблиц {b.tables}, "
          f"источников {len(b.cite_order)}, приложений {b.appendices}")

if __name__ == "__main__":
    main()

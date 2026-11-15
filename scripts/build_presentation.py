#!/usr/bin/env python3
"""Сборка презентации для защиты (структура — по docs/SPEC.md).

Запуск: .venv/bin/python scripts/build_presentation.py
Результат: docs/report/build/Хамидуллин_ИКБО-14-24_презентация.pptx
"""
from pathlib import Path

from PIL import Image
from pptx import Presentation
from pptx.dml.color import RGBColor
from pptx.enum.shapes import MSO_SHAPE
from pptx.enum.text import MSO_ANCHOR, PP_ALIGN
from pptx.util import Cm, Pt

ROOT = Path(__file__).resolve().parent.parent
DIAGRAMS = ROOT / "docs" / "diagrams"
IMG = ROOT / "docs" / "report" / "img"
OUT = ROOT / "docs" / "report" / "build" / "Хамидуллин_ИКБО-14-24_презентация.pptx"

W, H = Cm(33.867), Cm(19.05)
MARGIN = Cm(1.5)
ACCENT = RGBColor(0x4B, 0x3F, 0xC9)
INK = RGBColor(0x1A, 0x1C, 0x23)
MUTED = RGBColor(0x5C, 0x63, 0x75)
LINE = RGBColor(0xD5, 0xD8, 0xE0)
FONT = "Arial"

prs = Presentation()
prs.slide_width, prs.slide_height = W, H
BLANK = prs.slide_layouts[6]
counter = 0

def text(slide, x, y, w, h, content, size=18, bold=False, color=INK, align=PP_ALIGN.LEFT, anchor=MSO_ANCHOR.TOP):
    """Текстовый блок; content — строка или список строк (абзацев)."""
    box = slide.shapes.add_textbox(x, y, w, h)
    tf = box.text_frame
    tf.word_wrap = True
    tf.vertical_anchor = anchor
    for side in ("left", "right", "top", "bottom"):
        setattr(tf, f"margin_{side}", 0)
    for i, line in enumerate([content] if isinstance(content, str) else content):
        par = tf.paragraphs[0] if i == 0 else tf.add_paragraph()
        par.alignment = align
        par.space_after = Pt(size * 0.45)
        run = par.add_run()
        run.text = line
        run.font.name, run.font.size, run.font.bold = FONT, Pt(size), bold
        run.font.color.rgb = color
    return box

def bullets(slide, x, y, w, h, items, size=18):
    return text(slide, x, y, w, h, ["•  " + item for item in items], size=size)

def picture(slide, path, x, y, w, h):
    """Вписывает изображение в прямоугольник с сохранением пропорций, по центру."""
    with Image.open(path) as im:
        ratio = im.width / im.height
    if w / h > ratio:
        pw, ph = int(h * ratio), h
    else:
        pw, ph = w, int(w / ratio)
    slide.shapes.add_picture(str(path), x + (w - pw) // 2, y + (h - ph) // 2, pw, ph)

def slide(title):
    """Слайд с заголовком, линией и номером."""
    global counter
    counter += 1
    s = prs.slides.add_slide(BLANK)
    text(s, MARGIN, Cm(0.9), W - 2 * MARGIN, Cm(1.6), title, size=28, bold=True, color=ACCENT)
    rule = s.shapes.add_shape(MSO_SHAPE.RECTANGLE, MARGIN, Cm(2.7), W - 2 * MARGIN, Cm(0.05))
    rule.fill.solid()
    rule.fill.fore_color.rgb = LINE
    rule.line.fill.background()
    text(s, W - MARGIN - Cm(2), H - Cm(1.1), Cm(2), Cm(0.6), str(counter + 1), size=12, color=MUTED,
         align=PP_ALIGN.RIGHT)
    return s

def table(s, x, y, w, rows, widths, size=14, row_h=Cm(0.95)):
    shape = s.shapes.add_table(len(rows), len(rows[0]), x, y, w, row_h * len(rows))
    tbl = shape.table
    total = sum(widths)
    for c, cw in enumerate(widths):
        tbl.columns[c].width = int(w * cw / total)
    for r, row in enumerate(rows):
        for c, value in enumerate(row):
            cell = tbl.cell(r, c)
            cell.fill.solid()
            cell.fill.fore_color.rgb = ACCENT if r == 0 else (RGBColor(0xF4, 0xF5, 0xF9) if r % 2 else
                                                              RGBColor(0xFF, 0xFF, 0xFF))
            cell.margin_left = cell.margin_right = Cm(0.25)
            cell.vertical_anchor = MSO_ANCHOR.MIDDLE
            par = cell.text_frame.paragraphs[0]
            par.alignment = PP_ALIGN.LEFT if c == 0 else PP_ALIGN.CENTER
            run = par.add_run()
            run.text = value
            run.font.name, run.font.size = FONT, Pt(size)
            run.font.bold = r == 0 or value.startswith("Микросервисы") or value == "4,40"
            run.font.color.rgb = RGBColor(0xFF, 0xFF, 0xFF) if r == 0 else INK

TOP = Cm(3.3)
BODY_H = H - TOP - Cm(1.4)
FULL_W = W - 2 * MARGIN
HALF = (FULL_W - Cm(1)) // 2
RIGHT = MARGIN + HALF + Cm(1)

s = prs.slides.add_slide(BLANK)
text(s, MARGIN, Cm(1.0), FULL_W, Cm(2.6),
     ["МИРЭА – Российский технологический университет",
      "Институт информационных технологий · Кафедра инструментального и прикладного программного обеспечения"],
     size=14, color=MUTED, align=PP_ALIGN.CENTER)
text(s, MARGIN, Cm(4.6), FULL_W, Cm(1.2), "Курсовая работа по дисциплине «Архитектура клиент-серверных приложений»",
     size=18, color=MUTED, align=PP_ALIGN.CENTER)
text(s, Cm(3), Cm(6.4), W - Cm(6), Cm(5),
     "Разработка и обоснование архитектуры клиент-серверного приложения для стримингового сервиса",
     size=34, bold=True, color=ACCENT, align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE)
text(s, MARGIN, Cm(13.2), FULL_W, Cm(3),
     ["Студент: Хамидуллин Марат Рустамович, группа ИКБО-14-24",
      "Руководитель: ст. преподаватель Ермаков Сергей Романович"],
     size=18, align=PP_ALIGN.CENTER)
text(s, MARGIN, H - Cm(1.8), FULL_W, Cm(0.8), "Москва, 2026", size=14, color=MUTED, align=PP_ALIGN.CENTER)

s = slide("Цель и задачи работы")
text(s, MARGIN, TOP, FULL_W, Cm(2.4),
     "Цель — разработать и обосновать архитектуру клиент-серверного приложения для стримингового сервиса "
     "и подтвердить её работоспособность на прототипе.", size=20, bold=True)
text(s, MARGIN, TOP + Cm(2.8), FULL_W, Cm(0.9), "Задачи:", size=18, color=MUTED)
bullets(s, MARGIN, TOP + Cm(3.8), FULL_W, Cm(10), [
    "описать предметную область, сформировать функциональные и нефункциональные требования;",
    "определить ограничения проекта, сроки и этапы;",
    "сравнить архитектурные стили и выбрать наиболее подходящий;",
    "разработать диаграммы компонентов, взаимодействия, данных и инфраструктуры, описать контракты API;",
    "определить применимость паттернов проектирования;",
    "обосновать выбор технологий;",
    "разработать MVP-прототип и развернуть его в Kubernetes.",
], size=20)

s = slide("Глава 1. Предметная область и требования")
bullets(s, MARGIN, TOP, HALF, BODY_H, [
    "Сервис видео по запросу: загрузка → транскодирование → просмотр.",
    "Адаптивная потоковая передача по HLS: варианты качества 360p и 720p, сегменты по 4 секунды.",
    "Роли: гость, зритель, автор; системный процесс транскодирования.",
    "11 функциональных требований — все реализованы в прототипе.",
    "9 нефункциональных требований по модели качества ГОСТ Р ИСО/МЭК 25010.",
    "Ограничения: один исполнитель, один сервер, заданный стек, до 100 одновременных зрителей.",
], size=20)
picture(s, DIAGRAMS / "usecase.png", RIGHT, TOP, HALF, BODY_H)

s = slide("Глава 2. Выбор архитектурного стиля")
table(s, MARGIN, TOP, FULL_W, [
    ["Архитектурный стиль", "Масштаби-\nруемость\n0,25", "Производи-\nтельность\n0,20", "Простота\n0,20",
     "Совмести-\nмость\n0,15", "Изоляция\nотказов\n0,20", "Итог"],
    ["Монолит", "2", "4", "5", "5", "2", "3,45"],
    ["Модульный монолит", "2", "4", "4", "5", "2", "3,25"],
    ["SOA", "3", "3", "2", "3", "3", "2,80"],
    ["Микросервисы", "5", "4", "3", "5", "5", "4,40"],
    ["Событийно-ориентированная", "5", "3", "2", "4", "4", "3,65"],
    ["Бессерверная", "4", "2", "3", "2", "4", "3,10"],
], widths=[3.4, 1.6, 1.6, 1.4, 1.5, 1.5, 1.1], size=14, row_h=Cm(1.05))
bullets(s, MARGIN, TOP + Cm(9.2), FULL_W, Cm(5), [
    "Решающий довод: разные профили нагрузки. Транскодирование ограничено процессором, раздача — "
    "вводом-выводом, каталог — числом коротких запросов.",
    "Принятые компромиссы: REST вместо брокера сообщений, очередь заданий в PostgreSQL, "
    "один сервер СУБД с отдельной базой на сервис.",
], size=19)

s = slide("Глава 3. Компоненты системы")
picture(s, DIAGRAMS / "components.png", MARGIN, TOP, HALF + Cm(1.5), BODY_H)
bullets(s, RIGHT + Cm(1.5), TOP, HALF - Cm(1.5), BODY_H, [
    "gateway — единая точка входа: маршрутизация, проверка JWT, ограничение частоты запросов.",
    "auth — учётные записи, выпуск токенов (RS256), открытые ключи JWKS.",
    "catalog — метаданные, поиск, оценки, история.",
    "media — приём файлов, очередь и транскодирование, раздача HLS.",
    "У каждого сервиса своя база данных; файлы — в объектном хранилище.",
    "Внутренние интерфейсы /internal шлюз наружу не публикует.",
], size=19)

s = slide("Глава 3. Загрузка и транскодирование видео")
picture(s, DIAGRAMS / "seq-upload.png", MARGIN, TOP, HALF + Cm(3.5), BODY_H)
bullets(s, RIGHT + Cm(3.5), TOP, HALF - Cm(3.5), BODY_H, [
    "Приём файла отделён от обработки: ответ 202 возвращается сразу после сохранения.",
    "Воркеры забирают задания запросом с FOR UPDATE SKIP LOCKED и не мешают друг другу.",
    "Согласованность двух сервисов — порядком шагов и компенсацией при сбое.",
    "Временный сбой — повтор до трёх раз; битый файл — статус failed.",
], size=19)

s = slide("Глава 3. Модель данных и контракты")
picture(s, DIAGRAMS / "er.png", MARGIN, TOP, HALF, BODY_H)
bullets(s, RIGHT, TOP, HALF, BODY_H, [
    "Три базы данных PostgreSQL, семь таблиц; связи между базами — логические, по идентификаторам.",
    "Полнотекстовый поиск с русской морфологией: генерируемый столбец tsvector и индекс GIN.",
    "Очередь заданий — таблица с частичным индексом по незавершённым заданиям.",
    "Контракты всех сервисов описаны в OpenAPI 3.1 (каталог api/).",
    "Ошибки — в едином формате RFC 9457, списки — постранично, изменения идемпотентны.",
], size=19)

s = slide("Глава 3. Физическая инфраструктура")
picture(s, DIAGRAMS / "deployment.png", MARGIN, TOP, HALF, BODY_H)
bullets(s, RIGHT, TOP, HALF, BODY_H, [
    "Kubernetes: сервисы без состояния — по два экземпляра, обновление без простоя.",
    "media масштабируется автоматически от 1 до 4 экземпляров по загрузке процессора.",
    "PostgreSQL и MinIO — StatefulSet с постоянными томами.",
    "Ingress: /api → шлюз, остальное → клиентское приложение.",
    "Проверки запуска, работоспособности и готовности; контейнеры без прав root.",
    "Jenkins: анализ и тесты → сборка образов → публикация → развёртывание.",
], size=19)

s = slide("Главы 4–5. Паттерны и технологии")
text(s, MARGIN, TOP, HALF, Cm(1), "Паттерны: 14 рассмотрено, 11 применено", size=18, bold=True)
bullets(s, MARGIN, TOP + Cm(1.3), HALF, BODY_H, [
    "MVC: пакеты handler, service, model в каждом сервисе.",
    "API Gateway, Database per Service, Access Token.",
    "Repository и обращение зависимостей — тесты без базы данных.",
    "Competing Consumers — воркеры транскодирования.",
    "Saga в упрощённом виде — компенсация при загрузке.",
    "Не применены: CQRS, Event Sourcing, Circuit Breaker — с обоснованием.",
], size=19)
text(s, RIGHT, TOP, HALF, Cm(1), "Технологии", size=18, bold=True)
bullets(s, RIGHT, TOP + Cm(1.3), HALF, BODY_H, [
    "Go 1.27: образы сервисов 18–24 МБ, встроенная конкурентность.",
    "REST и OpenAPI: единый протокол с HLS, кеширование HTTP.",
    "PostgreSQL 17: транзакции, поиск и очередь без отдельных систем.",
    "FFmpeg (H.264, AAC), hls.js — адаптивный битрейт.",
    "TypeScript, React, Sass, Vite — клиент.",
    "Docker, Kubernetes, Jenkins — поставка и эксплуатация.",
], size=19)

s = slide("Глава 6. Прототип «Поток»")
picture(s, IMG / "home.png", MARGIN, TOP, HALF, Cm(9.2))
picture(s, IMG / "watch.png", RIGHT, TOP, HALF, Cm(9.2))
text(s, MARGIN, TOP + Cm(9.4), HALF, Cm(0.8), "Лента видео с поиском", size=13, color=MUTED, align=PP_ALIGN.CENTER)
text(s, RIGHT, TOP + Cm(9.4), HALF, Cm(0.8), "Просмотр с выбором качества", size=13, color=MUTED,
     align=PP_ALIGN.CENTER)
bullets(s, MARGIN, TOP + Cm(10.6), FULL_W, Cm(4), [
    "4 сервиса на Go (около 3200 строк), клиент на TypeScript и Sass (около 2000 строк), 5 образов Docker.",
    "Работает на локальном стенде Docker Compose и в кластере Kubernetes через Ingress.",
], size=19)

s = slide("Глава 6. Тестирование")
table(s, MARGIN, TOP, FULL_W, [
    ["Вид проверки", "Результат"],
    ["Модульные тесты бизнес-логики, шлюза, воркера и транскодера", "23 теста пройдены"],
    ["Сквозной сценарий через внешний API (Docker Compose и Kubernetes)", "37 проверок пройдены"],
    ["Сценарий в браузере: загрузка, воспроизведение, смена качества, история", "ошибок нет"],
    ["Время ответа ленты каталога (95 % запросов)", "до 4,2 мс"],
    ["Раздача сегментов по 1,3 МБ, 20 соединений", "387 запросов/с"],
    ["Транскодирование видео 720p длительностью 24 с", "7,7 с"],
    ["Ограничение частоты: 200 запросов подряд", "158 отклонены (429)"],
], widths=[3.4, 1.4], size=15, row_h=Cm(1.1))
text(s, MARGIN, TOP + Cm(9.8), FULL_W, Cm(3),
     "Измерения выполнены на локальном стенде при малом объёме данных и характеризуют накладные расходы "
     "архитектуры. Автомасштабирование под нагрузкой и конвейер на сервере Jenkins не проверялись.",
     size=14, color=MUTED)

s = slide("Результаты, выносимые на защиту")
bullets(s, MARGIN, TOP, FULL_W, BODY_H, [
    "Обоснование выбора микросервисной архитектуры: сравнение шести стилей по пяти взвешенным критериям.",
    "Архитектура сервиса: четыре сервиса за шлюзом API, отдельная база данных у каждого, "
    "асинхронное транскодирование через очередь заданий.",
    "Комплект из девяти диаграмм UML и ER-модели, контракты четырёх сервисов в OpenAPI.",
    "Анализ применимости четырнадцати паттернов проектирования.",
    "Работающий прототип, реализующий все функциональные требования и развёрнутый в Kubernetes.",
    "Вывод: архитектура оправдана неоднородностью функций сервиса; основная сложность — на стыках "
    "сервисов, и выявляется она только при развёртывании прототипа.",
], size=20)

s = prs.slides.add_slide(BLANK)
text(s, MARGIN, Cm(6.5), FULL_W, Cm(4), "Спасибо за внимание", size=44, bold=True, color=ACCENT,
     align=PP_ALIGN.CENTER, anchor=MSO_ANCHOR.MIDDLE)
text(s, MARGIN, Cm(11), FULL_W, Cm(1.5), "Хамидуллин М. Р., ИКБО-14-24", size=18, color=MUTED, align=PP_ALIGN.CENTER)

OUT.parent.mkdir(parents=True, exist_ok=True)
prs.save(OUT)
print(f"{OUT.relative_to(ROOT)}: слайдов {len(prs.slides)}")

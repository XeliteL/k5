#!/usr/bin/env python3
"""Анализ PDF-версии записки: номера страниц заголовков и таблицы, разорванные между страницами.

Результат записывается в docs/report/build/pages.json и используется при следующей сборке.
Код возврата 3 означает, что результат совпал с предыдущим проходом (сборка устойчива).
"""
import json
import re
import subprocess
import sys
from pathlib import Path

build, name = Path(sys.argv[1]), sys.argv[2]
text = subprocess.run(["pdftotext", "-layout", str(build / f"{name}.pdf"), "-"],
                      capture_output=True, text=True, check=True).stdout
pages = text.split("\f")
if pages and not pages[-1].strip():
    pages.pop()


def norm(s):
    return re.sub(r"\s+", " ", s).strip()


headings = json.loads((build / "headings.json").read_text(encoding="utf-8"))
found, start = {}, 0
for h in headings:
    # Заголовки идут по порядку; строка должна совпасть целиком (в содержании к ней добавлен номер).
    for n in range(start, len(pages)):
        lines = [norm(line) for line in pages[n].split("\n")]
        joined = [norm(a + " " + b) for a, b in zip(lines, lines[1:])]
        if norm(h) in lines or norm(h) in joined:
            found[h], start = n + 1, n
            break
    else:
        print(f"ВНИМАНИЕ: заголовок не найден в PDF: {h}", file=sys.stderr)

pages_file = build / "pages.json"
prev = json.loads(pages_file.read_text(encoding="utf-8")) if pages_file.exists() else {}
breaks = list(prev.get("breaks", []))
for t in json.loads((build / "tables.json").read_text(encoding="utf-8")):
    caption = f"Таблица {t['number']} —"
    for page in pages:
        flat = norm(page)
        pos = flat.find(caption)
        if pos < 0:
            continue
        # Последняя строка таблицы не на той же странице, что и название, — таблица разорвана.
        if norm(t["last"])[:14] not in flat[pos:] and t["number"] not in breaks:
            breaks.append(t["number"])
        break

result = {"total": len(pages), "headings": found, "breaks": breaks}
pages_file.write_text(json.dumps(result, ensure_ascii=False, indent=1), encoding="utf-8")
print(f"проход: страниц {len(pages)}, таблиц перенесено на новую страницу: {len(breaks)}")
sys.exit(3 if result == prev else 0)

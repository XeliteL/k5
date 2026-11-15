#!/usr/bin/env bash
# Сборка пояснительной записки: docs/report/*.md -> .docx и .pdf.
# Сборка многопроходная: по PDF определяются номера страниц для содержания и таблицы,
# разорванные между страницами (они переносятся на новую страницу), пока результат не устоится.
set -euo pipefail
cd "$(dirname "$0")/.."

VENV=.venv
BUILD=docs/report/build
NAME="Хамидуллин_ИКБО-14-24"
X2T="${X2T:-/opt/onlyoffice/desktopeditors/converter/x2t}"
OO_FONTS="${OO_FONTS:-$HOME/.local/share/onlyoffice/desktopeditors/data/fonts}"

if [[ ! -x $VENV/bin/python ]]; then
  python3 -m venv "$VENV"
  "$VENV/bin/pip" install -q python-docx python-pptx pyyaml pillow
fi
mkdir -p "$BUILD"
rm -f "$BUILD/pages.json"

to_pdf() { # x2t не работает с путями в кириллице — конвертация идёт во временном каталоге
  local work; work="$(mktemp -d)"
  cp "$BUILD/$NAME.docx" "$work/in.docx"
  mkdir "$work/tmp"
  cat > "$work/task.xml" <<XML
<?xml version="1.0" encoding="utf-8"?>
<TaskQueueDataConvert>
  <m_sFileFrom>$work/in.docx</m_sFileFrom>
  <m_sFileTo>$work/out.pdf</m_sFileTo>
  <m_nFormatTo>513</m_nFormatTo>
  <m_sTempDir>$work/tmp</m_sTempDir>
  <m_sAllFontsPath>$OO_FONTS/AllFonts.js</m_sAllFontsPath>
  <m_sFontDir>$OO_FONTS</m_sFontDir>
</TaskQueueDataConvert>
XML
  "$X2T" "$work/task.xml" >/dev/null 2>&1
  mv "$work/out.pdf" "$BUILD/$NAME.pdf"
  rm -r "$work"
}

"$VENV/bin/python" scripts/build_report.py

if [[ ! -x $X2T ]] || ! command -v pdftotext >/dev/null; then
  echo "Конвертер PDF не найден: содержание собрано без номеров страниц (обновите его в редакторе)." >&2
  exit 0
fi

for pass in 1 2 3 4 5 6; do
  to_pdf
  status=0
  "$VENV/bin/python" scripts/report_pages.py "$BUILD" "$NAME" || status=$?
  [[ $status == 3 ]] && break
  [[ $status == 0 ]] || exit "$status"
  "$VENV/bin/python" scripts/build_report.py
done

PAGES="$(pdfinfo "$BUILD/$NAME.pdf" | awk '/^Pages:/ {print $2}')"
echo "Готово: $BUILD/$NAME.docx и .pdf — $PAGES стр."
if (( PAGES > 50 )); then
  echo "ВНИМАНИЕ: объём превышает 50 страниц." >&2
fi

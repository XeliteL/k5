#!/usr/bin/env bash
set -euo pipefail

BASE="${BASE_URL:-http://localhost:3000}/api/v1"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

pass() { printf '  \033[32mOK\033[0m  %s\n' "$1"; }
fail() { printf '  \033[31mFAIL\033[0m %s\n' "$1" >&2; exit 1; }

http() {
  local method="$1" path="$2"; shift 2
  curl -sS -o "$WORK/body" -w '%{http_code}' -X "$method" "$BASE$path" "$@" > "$WORK/code"
  cat "$WORK/body"
}
expect() { # expect КОД ОПИСАНИЕ
  local code; code="$(cat "$WORK/code")"
  [[ "$code" == "$1" ]] && pass "$2 ($code)" || fail "$2: ожидался $1, получен $code: $(cat "$WORK/body")"
}
json() { python3 -c "import json,sys; d=json.load(sys.stdin); print(eval(sys.argv[1], {'d': d}))" "$1"; }

SUFFIX="$(date +%s)$RANDOM"
EMAIL="e2e-$SUFFIX@example.com"

echo "== Аутентификация"
OWNER="$(http POST /auth/register -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"username\":\"e2e_$SUFFIX\",\"password\":\"correct-horse\"}")"
expect 201 "регистрация"
TOKEN="$(json "d['tokens']['access_token']" <<<"$OWNER")"
REFRESH="$(json "d['tokens']['refresh_token']" <<<"$OWNER")"
AUTH=(-H "Authorization: Bearer $TOKEN")

http POST /auth/register -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"username\":\"other_$SUFFIX\",\"password\":\"correct-horse\"}" >/dev/null
expect 409 "повторная регистрация с тем же e-mail отклонена"

http POST /auth/login -H 'Content-Type: application/json' -d "{\"email\":\"$EMAIL\",\"password\":\"wrong-pass\"}" >/dev/null
expect 401 "вход с неверным паролем отклонён"

[[ "$(http GET /auth/me "${AUTH[@]}" | json "d['email']")" == "$EMAIL" ]] || fail "/auth/me вернул чужой профиль"
expect 200 "профиль по access-токену"

http GET /auth/me -H 'Authorization: Bearer garbage' >/dev/null;  expect 401 "поддельный токен отклонён шлюзом"
http GET /auth/me -H 'X-User-ID: 00000000-0000-0000-0000-000000000000' >/dev/null
expect 401 "подстановка X-User-ID клиентом не работает"

NEW="$(http POST /auth/refresh -H 'Content-Type: application/json' -d "{\"refresh_token\":\"$REFRESH\"}")"
expect 200 "обновление токенов"
http POST /auth/refresh -H 'Content-Type: application/json' -d "{\"refresh_token\":\"$REFRESH\"}" >/dev/null
expect 401 "повторное использование refresh-токена отклонено"
TOKEN="$(json "d['tokens']['access_token']" <<<"$NEW")"; AUTH=(-H "Authorization: Bearer $TOKEN")

echo "== Создание и загрузка видео"
http POST /videos -H 'Content-Type: application/json' -d '{"title":"x"}' >/dev/null
expect 401 "создание видео без входа отклонено"

TITLE="Тестовое видео $SUFFIX"
VIDEO_ID="$(http POST /videos "${AUTH[@]}" -H 'Content-Type: application/json' \
  -d "{\"title\":\"$TITLE\",\"description\":\"Сквозной сценарий\"}" | json "d['id']")"
expect 201 "запись в каталоге создана"

http GET "/videos/$VIDEO_ID" >/dev/null;               expect 404 "черновик не виден посторонним"
http GET "/media/$VIDEO_ID/master.m3u8" >/dev/null;    expect 404 "поток недоступен до загрузки"

echo "not a video" > "$WORK/fake.txt"
http POST "/media/uploads/$VIDEO_ID" "${AUTH[@]}" -F "file=@$WORK/fake.txt;type=text/plain" >/dev/null
expect 400 "файл, не являющийся видео, отклонён"

ffmpeg -nostdin -loglevel error -y -f lavfi -i "testsrc2=duration=10:size=1280x720:rate=25" \
  -f lavfi -i "sine=frequency=440:duration=10" -c:v libx264 -preset ultrafast -pix_fmt yuv420p \
  -c:a aac -shortest "$WORK/sample.mp4"
http POST "/media/uploads/$VIDEO_ID" "${AUTH[@]}" -F "file=@$WORK/sample.mp4;type=video/mp4" >/dev/null
expect 202 "файл принят, задание поставлено в очередь"

echo "== Транскодирование"
STATUS=processing
for _ in $(seq 1 90); do
  STATUS="$(http GET "/videos/$VIDEO_ID" "${AUTH[@]}" | json "d['status']")"
  [[ "$STATUS" != processing ]] && break
  sleep 1
done
[[ "$STATUS" == ready ]] && pass "видео обработано и опубликовано" || fail "статус видео: $STATUS"
[[ "$(http GET "/videos/$VIDEO_ID" | json "d['duration_sec']")" == 10 ]] && pass "длительность определена (10 с)" || fail "неверная длительность"

echo "== Воспроизведение"
MASTER="$(http GET "/media/$VIDEO_ID/master.m3u8")"; expect 200 "мастер-плейлист"
grep -q '360p/index.m3u8' <<<"$MASTER" && grep -q '720p/index.m3u8' <<<"$MASTER" \
  && pass "в лестнице качеств 360p и 720p" || fail "неполный мастер-плейлист: $MASTER"
for r in 360p 720p; do
  SEG="$(http GET "/media/$VIDEO_ID/$r/index.m3u8" | grep -m1 '\.ts$')"
  http GET "/media/$VIDEO_ID/$r/$SEG" >/dev/null; expect 200 "сегмент $r/$SEG"
  ffprobe -v error -show_entries stream=codec_name,height -of csv=p=0 "$WORK/body" | grep -q "h264,${r%p}" \
    && pass "сегмент $r — корректный H.264 высотой ${r%p}" || fail "сегмент $r повреждён"
done
http GET "/media/$VIDEO_ID/360p/seg_0000.ts" -H 'Range: bytes=0-187' >/dev/null; expect 206 "частичная выдача (Range)"
http GET "/media/$VIDEO_ID/thumb.jpg" >/dev/null; expect 200 "обложка"
http GET "/media/$VIDEO_ID/..%2F..%2Foriginals%2F$VIDEO_ID%2Fsource" >/dev/null; expect 404 "исходный файл недоступен извне"
http GET "/internal/videos/$VIDEO_ID" >/dev/null; expect 404 "внутренний API не маршрутизируется шлюзом"

echo "== Каталог: поиск, лайки, просмотры, история"
[[ "$(http GET /videos --get --data-urlencode "q=$SUFFIX" | json "d['total']")" == 1 ]] \
  && pass "видео находится поиском" || fail "поиск не нашёл видео"
[[ "$(http PUT "/videos/$VIDEO_ID/like" "${AUTH[@]}" | json "d['likes_count']")" == 1 ]] && pass "лайк поставлен" || fail "лайк"
[[ "$(http PUT "/videos/$VIDEO_ID/like" "${AUTH[@]}" | json "d['likes_count']")" == 1 ]] && pass "повторный лайк идемпотентен" || fail "лайк не идемпотентен"
http POST "/videos/$VIDEO_ID/view" >/dev/null; expect 204 "просмотр учтён"
http PUT "/me/history/$VIDEO_ID" "${AUTH[@]}" -H 'Content-Type: application/json' -d '{"position_sec":7}' >/dev/null
expect 204 "позиция просмотра сохранена"
[[ "$(http GET /me/history "${AUTH[@]}" | json "d['items'][0]['position_sec']")" == 7 ]] && pass "история содержит позицию" || fail "история"
V="$(http GET "/videos/$VIDEO_ID" "${AUTH[@]}")"
[[ "$(json "(d['views_count'], d['likes_count'], d['liked_by_me'])" <<<"$V")" == "(1, 1, True)" ]] \
  && pass "счётчики и liked_by_me согласованы" || fail "счётчики: $V"

echo "== Права доступа и удаление"
OTHER_TOKEN="$(http POST /auth/register -H 'Content-Type: application/json' \
  -d "{\"email\":\"e2e-other-$SUFFIX@example.com\",\"username\":\"e2e_o_$SUFFIX\",\"password\":\"correct-horse\"}" \
  | json "d['tokens']['access_token']")"
http DELETE "/videos/$VIDEO_ID" -H "Authorization: Bearer $OTHER_TOKEN" >/dev/null; expect 403 "чужое видео удалить нельзя"
http DELETE "/videos/$VIDEO_ID" "${AUTH[@]}" >/dev/null;                            expect 204 "автор удалил видео"
http GET "/videos/$VIDEO_ID" >/dev/null;                                            expect 404 "видео исчезло из каталога"
http GET "/media/$VIDEO_ID/master.m3u8" >/dev/null;                                 expect 404 "файлы удалены из хранилища"

echo
echo "Все проверки пройдены."

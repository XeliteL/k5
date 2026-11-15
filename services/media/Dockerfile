# Контекст сборки — каталог services/ (нужен общий модуль pkg).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY pkg/ pkg/
COPY media/go.mod media/go.sum media/
RUN cd media && go mod download
COPY media/ media/
RUN cd media && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/media ./cmd/media

# Сервису нужен ffmpeg, поэтому вместо distroless используется alpine.
FROM alpine:3.22
RUN apk add --no-cache ffmpeg && adduser -D -u 10001 app
COPY --from=build /out/media /usr/local/bin/media
USER 10001
ENV WORK_DIR=/tmp
EXPOSE 8083
ENTRYPOINT ["/usr/local/bin/media"]

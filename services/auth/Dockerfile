# Контекст сборки — каталог services/ (нужен общий модуль pkg).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY pkg/ pkg/
COPY auth/go.mod auth/go.sum auth/
RUN cd auth && go mod download
COPY auth/ auth/
RUN cd auth && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/auth ./cmd/auth

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/auth /auth
EXPOSE 8081
ENTRYPOINT ["/auth"]

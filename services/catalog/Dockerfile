# Контекст сборки — каталог services/ (нужен общий модуль pkg).
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY pkg/ pkg/
COPY catalog/go.mod catalog/go.sum catalog/
RUN cd catalog && go mod download
COPY catalog/ catalog/
RUN cd catalog && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/catalog ./cmd/catalog

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/catalog /catalog
EXPOSE 8082
ENTRYPOINT ["/catalog"]

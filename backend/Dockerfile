# syntax=docker/dockerfile:1

# ---------- build ----------
FROM golang:1.26-alpine AS build
WORKDIR /src

# Cache de dependências separado do código-fonte.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=none
ARG BUILD_TIME=unknown
ENV CGO_ENABLED=0 GOOS=linux

RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildTime=${BUILD_TIME}" && \
    go build -trimpath -ldflags "$LDFLAGS" -o /out/api ./cmd/api && \
    go build -trimpath -ldflags "-s -w" -o /out/migrate ./cmd/migrate && \
    go build -trimpath -ldflags "-s -w" -o /out/seed ./cmd/seed && \
    mkdir -p /out/uploads

# ---------- desenvolvimento (hot reload com air) ----------
FROM golang:1.26-alpine AS dev
WORKDIR /src
RUN go install github.com/air-verse/air@v1.61.7
COPY go.mod go.sum ./
RUN go mod download
CMD ["air", "-c", ".air.toml"]

# ---------- runtime ----------
# distroless: sem shell nem gerenciador de pacotes, roda como usuário não-root.
FROM gcr.io/distroless/static-debian12:nonroot AS runtime
COPY --from=build /out/api /app/api
COPY --from=build /out/migrate /app/migrate
COPY --from=build /out/seed /app/seed
# Diretório das fotos já pertencente ao usuário nonroot (65532): um volume
# nomeado montado aqui herda essa permissão na primeira criação.
COPY --from=build --chown=65532:65532 /out/uploads /data/uploads
ENV UPLOAD_DIR=/data/uploads
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=3 CMD ["/app/api", "-healthcheck"]
ENTRYPOINT ["/app/api"]

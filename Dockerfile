FROM docker.io/library/golang:1.27-alpine AS builder

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/daily-reader ./cmd/server

FROM docker.io/library/alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /data
COPY --from=builder /out/daily-reader /usr/local/bin/daily-reader

ENV ADDR=:8080 \
    DB_PATH=/data/daily.db \
    TZ=Europe/Warsaw

EXPOSE 8080

ENTRYPOINT ["/usr/local/bin/daily-reader"]

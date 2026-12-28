FROM golang:1.23-alpine AS builder

WORKDIR /src
COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/unalone-api ./cmd/api

FROM alpine:3.21

RUN adduser -D -H -u 10001 appuser
USER appuser

COPY --from=builder /out/unalone-api /usr/local/bin/unalone-api

EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/unalone-api"]

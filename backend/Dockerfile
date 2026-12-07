FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/phygital-api ./cmd/api

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 app
WORKDIR /app
COPY --from=build /out/phygital-api /app/phygital-api
RUN mkdir -p /data/uploads && chown -R app:app /data /app
USER app
EXPOSE 8080
ENTRYPOINT ["/app/phygital-api"]

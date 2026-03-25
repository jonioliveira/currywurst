FROM golang:1.26-alpine AS builder

WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /currywurst ./cmd/server

FROM scratch

COPY --from=builder /currywurst /currywurst

EXPOSE 8080

ENTRYPOINT ["/currywurst"]

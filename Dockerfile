
FROM golang:1.25-alpine AS builder


RUN apk add --no-cache git

WORKDIR /app


COPY go.mod go.sum ./
RUN go mod download


COPY . .


RUN CGO_ENABLED=0 GOOS=linux go build -o /app/server ./cmd/api


FROM alpine:latest

WORKDIR /app


COPY --from=builder /app/server .
COPY --from=builder /app/migrations ./migrations
COPY static ./static


EXPOSE 8080


CMD ["./server"]
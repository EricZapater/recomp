# Build stage (context: arrel del repositori)
FROM golang:1.26-alpine AS builder
WORKDIR /app

COPY backend/go.mod backend/go.sum ./backend/
WORKDIR /app/backend
RUN go mod download

COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -ldflags="-w -s" -o /server ./cmd/api

# Final minimal stage
FROM alpine:3.20
WORKDIR /app
RUN apk --no-cache add ca-certificates tzdata

COPY --from=builder /server ./server
COPY db ./db
COPY prompts ./prompts
COPY schemas ./schemas
COPY data ./data

RUN mkdir -p /app/uploads
VOLUME ["/app/uploads"]
EXPOSE 8080
CMD ["./server"]

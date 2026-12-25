# Build stage
FROM golang:1.26.10-alpine AS builder
WORKDIR /app
# The build context is the project root: go.work ties the modules together there.
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-w -s" -o server ./backend/cmd/server
# Runtime stage
FROM alpine:3.19
RUN apk --no-cache add ca-certificates tzdata
WORKDIR /app
COPY --from=builder /app/server .
COPY --from=builder /app/config.yaml .
COPY --from=builder /app/html ./html
COPY --from=builder /app/permissions.yaml ./permissions.yaml
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://127.0.0.1:3000/health || exit 1
EXPOSE 3000
USER 1000:1000
CMD ["./server"]

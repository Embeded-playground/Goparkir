# Stage 1: Build statically linked binary using official Golang compiler
FROM docker.io/library/golang:1.27-alpine AS builder

WORKDIR /app

# Cache Go modules
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and build
COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-w -s" -o /bin/goparkir-server ./cmd/server

# Stage 2: Minimal rootless distroless runtime
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /bin/goparkir-server /app/goparkir-server

USER nonroot:nonroot
EXPOSE 8080

ENTRYPOINT ["/app/goparkir-server"]

# Build stage
FROM golang:1.27-alpine AS builder

WORKDIR /build

# Download dependencies first (better caching)
COPY go.mod go.sum ./
RUN go mod download

# Copy source and build
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-w -s" -o server ./cmd/server

# Runtime stage
FROM alpine:3.25

# Certificates to reach Resend, and the time zones TZ can name
RUN apk --no-cache add ca-certificates tzdata

WORKDIR /app

COPY --from=builder /build/server .

# The ID is fixed because the files in the data volume belong to it, also after the next build. A
# new volume takes over the owner of this directory.
RUN adduser -D -H -u 10001 vacay && mkdir data && chown vacay:vacay data
USER vacay

EXPOSE 3000

CMD ["./server"]

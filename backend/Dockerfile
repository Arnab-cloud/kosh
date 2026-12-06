# Build context: backend/
#   docker build -t kosh-api ./backend

FROM golang:1.24-alpine AS build
WORKDIR /src

# Download dependencies first so this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kosh-api ./cmd/server

# distroless/static includes CA certificates, which TLS connections to
# Supabase need, and runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/kosh-api /kosh-api
EXPOSE 8080
ENTRYPOINT ["/kosh-api"]

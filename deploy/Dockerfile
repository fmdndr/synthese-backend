# File: deploy/Dockerfile
# Multi-stage Dockerfile parametrized by the target service.
#
# Build any of the three Synthese services from a single image:
#   docker build -f deploy/Dockerfile --build-arg SERVICE=gateway   -t synthese/gateway:dev   .
#   docker build -f deploy/Dockerfile --build-arg SERVICE=nutrition -t synthese/nutrition:dev .
#   docker build -f deploy/Dockerfile --build-arg SERVICE=vision    -t synthese/vision:dev    .

# ---------- Stage 1: builder --------------------------------------------------
FROM golang:1.26-alpine AS builder

ARG SERVICE
RUN test -n "${SERVICE}" || (echo "SERVICE build-arg is required (gateway|nutrition|vision)" && exit 1)

ENV CGO_ENABLED=0 \
    GOOS=linux \
    GOFLAGS=-trimpath

WORKDIR /src

# Cache deps independently of source changes.
COPY go.mod go.sum ./
RUN go mod download

# Now bring in the rest.
COPY . .

# Strip symbols and DWARF for a smaller binary; -s -w is the well-known combo.
RUN go build -ldflags="-s -w" -o /out/app "./cmd/${SERVICE}"

# ---------- Stage 2: runtime --------------------------------------------------
# scratch keeps the attack surface near zero; we only need CA certs for outbound TLS
# (e.g., future vision provider) — copy them from the builder.
FROM scratch AS runtime

# Default to a non-root UID; Kubernetes will also enforce this via securityContext.
USER 65532:65532

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /out/app /app

# Gateway listens on 8080, gRPC services on 50051/50052 — expose all three so
# the same image works for any service.
EXPOSE 8080 50051 50052

ENTRYPOINT ["/app"]


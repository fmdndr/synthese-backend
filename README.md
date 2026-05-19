# Synthese — Backend

Distributed microservices backend for the Synthese AI calorie tracker.
Frontend (Kotlin Multiplatform) talks REST/JSON to a Go **Gateway**, which
fans out to internal **gRPC** services.

## Architecture

```
            ┌──────────────────────────────────┐
 KMP app ──►│  gateway   (chi + JWT, :8080)    │── REST/JSON public API
            └──────┬──────────────┬────────────┘
                   │ gRPC :50051  │ gRPC :50052
                   ▼              ▼
         ┌───────────────┐  ┌───────────────┐
         │  nutrition    │  │   vision      │
         │ (pgxpool)     │  │ (mock CV/NLP) │
         └──────┬────────┘  └───────────────┘
                │
         ┌──────▼──────┐
         │ PostgreSQL  │
         └─────────────┘
```

- **gateway** — public REST endpoint, validates JWT (HS256), translates JSON to protobuf, fans out to internal services. Reads `JWT_SECRET`.
- **nutrition** — gRPC server, owns the only Postgres connection pool, persists meals, computes macro splits per diet profile. Reads `DB_URL`.
- **vision** — gRPC server, mocks an AI food extractor (text → items, image → default plate). Stateless.

## Layout

```
api/proto/synthese.proto       single source of truth for all RPCs
api/proto/gen/synthesepb/      generated Go stubs (checked in)
cmd/{gateway,nutrition,vision} per-service main.go
internal/auth/                 JWT validator (gateway only)
internal/gateway/              HTTP handler, middleware, JSON DTOs
internal/nutrition/            gRPC impl, repository (pgx), macro calc
internal/vision/               gRPC impl, mock extractor
migrations/001_init.sql        nutrition DB schema
deploy/Dockerfile              multi-stage build, parametrized by SERVICE
deploy/k8s/                    K3s-ready manifests (Namespace + Secret + 3×Deployment/Service + Ingress)
Makefile                       proto, build, docker, run targets
```

## Quick start (local)

```bash
# 1. Copy and fill in the environment file (do NOT commit .env).
cp .env.example .env
# Edit .env: set DB_URL and JWT_SECRET to real values.
source .env

# 2. Regenerate stubs (only when synthese.proto changes).
make proto

# 3. Build everything.
make build

# 4. Run each service in a separate terminal.
make run-nutrition   # :50051
make run-vision      # :50052
make run-gateway     # :8080
```

## Public REST API (Gateway)

All endpoints under `/api/v1` require `Authorization: Bearer <jwt>` (HS256, `sub` claim = user UUID).

| Method | Path                          | Purpose                                     |
|--------|-------------------------------|---------------------------------------------|
| POST   | `/api/v1/meals`               | Log a meal from explicit `{food, grams}` items |
| POST   | `/api/v1/meals/from-vision`   | Send `image_base64` or `text`; vision → nutrition |
| GET    | `/api/v1/meals/summary`       | UTC-day macro aggregate for the caller      |
| GET    | `/healthz`                    | Liveness ping (unauthenticated)             |

Error envelope: `{"error": "description", "code": 400}`.

## Container build

```bash
make docker-gateway docker-nutrition docker-vision
# or
make docker IMAGE_TAG=$(git rev-parse --short HEAD)
```

The single `deploy/Dockerfile` builds any service via `--build-arg SERVICE=…`,
producing a ~10 MB `scratch`-based image per service.

## Deploy to K3s

See [`deploy/k8s/README.md`](deploy/k8s/README.md).

## Final-validation checklist

- ✅ Services communicate **only** via gRPC; no shared DB.
- ✅ Only the Nutrition Deployment receives `DB_URL`; only the Gateway receives `JWT_SECRET`.
- ✅ Gateway closes gRPC client conns on shutdown (`defer conn.Close()`); HTTP server uses `srv.Shutdown` on `SIGTERM`/`os.Interrupt`.
- ✅ Both gRPC servers respond to `SIGTERM` with `GracefulStop()`.
- ✅ Distinct ports for local testing: 8080 / 50051 / 50052.
- ✅ Standard `grpc.health.v1` is registered → K8s `grpc:` probes work out of the box.


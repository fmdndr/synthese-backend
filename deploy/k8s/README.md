# File: deploy/k8s/README.md
# Synthese on K3s

Manifests are numbered so a naive `kubectl apply -f deploy/k8s/` applies them
in the correct order.

```bash
# 1. Populate secrets (NEVER commit real values — use the template).
kubectl create namespace synthese
cp deploy/k8s/10-secrets.yaml.example deploy/k8s/10-secrets.yaml
# Edit deploy/k8s/10-secrets.yaml and fill in DB_URL and JWT_SECRET, then:
kubectl apply -f deploy/k8s/10-secrets.yaml

# Or create the secret imperatively without touching any file:
kubectl -n synthese create secret generic synthese-secrets \
  --from-literal=DB_URL='<POSTGRES_DSN>' \
  --from-literal=JWT_SECRET="$(openssl rand -hex 32)"

# 2. Apply the rest.
kubectl apply -f deploy/k8s/

# 3. Verify.
kubectl -n synthese get deploy,svc,ingress
kubectl -n synthese rollout status deploy/gateway
```

### What lives where

| Service     | Port  | Protocol | Talks to                                 |
|-------------|-------|----------|------------------------------------------|
| `gateway`   | 8080  | REST/JSON| `nutrition:50051`, `vision:50052` (gRPC) |
| `nutrition` | 50051 | gRPC     | PostgreSQL (`DB_URL` from secret)        |
| `vision`    | 50052 | gRPC     | (mock — no external deps yet)            |

### Notes

- Health probes use the standard `grpc.health.v1` service registered by each gRPC server.
- The Gateway is the **only** service that reads `JWT_SECRET`. Internal services trust the gateway-supplied `user_id`.
- Database access is **exclusive** to the Nutrition service — no other Deployment mounts `DB_URL`.
- For production-grade secret handling on K3s, wire in [sealed-secrets](https://github.com/bitnami-labs/sealed-secrets) or External Secrets Operator and drop the placeholder `10-secrets.yaml`.


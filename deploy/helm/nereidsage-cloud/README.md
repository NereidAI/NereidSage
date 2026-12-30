# NereidSage cloud gate Helm chart

Deploys the standalone (`NEREIDSAGE_STANDALONE=true`) NereidSage
instance used by NereidPilot as the cloud gate. It runs a stateless
Deployment backed by a CloudNativePG PostgreSQL cluster, exposes a
ClusterIP-only Service, and has no EdgeX keeper, no message bus and no
external access. The edge instance remains the EdgeX App Service chart
(`deploy/helm/nereidsage`).

The binary is PostgreSQL-only: it reads `NEREIDSAGE_DATABASE_URL` and
runs its schema migrations on startup.

## Prerequisites

- Kubernetes >= 1.27.
- The [CloudNativePG operator](https://cloudnative-pg.io/) installed
  cluster-wide (the chart renders a `postgresql.cnpg.io/Cluster`).
- A StorageClass for the database PVC (the cluster default is used when
  `postgresql.storage.storageClass` is empty).

## Install

Create the database credentials Secret (`kubernetes.io/basic-auth`,
keys `username` and `password`; use a URL-safe password because it is
embedded in the DSN):

```bash
kubectl create namespace nereidsage-cloud
kubectl -n nereidsage-cloud create secret generic nereidsage-cloud-pg-credentials \
  --type=kubernetes.io/basic-auth \
  --from-literal=username=sage \
  --from-literal=password="$(openssl rand -hex 24)"
```

Optionally create the management API token Secret (required unless
`auth.disabled=true`):

```bash
kubectl -n nereidsage-cloud create secret generic nereidsage-cloud-api \
  --from-literal=NEREIDSAGE_API_TOKEN="$(openssl rand -hex 32)"
```

Install from the repository's local chart path:

```bash
helm upgrade --install nereidsage-cloud deploy/helm/nereidsage-cloud \
  --namespace nereidsage-cloud \
  --create-namespace
```

The chart creates a single-instance CNPG Cluster
(`nereidsage-cloud-pg`) with database/owner `sage`, and wires the
Deployment to `nereidsage-cloud-pg-rw` using the credentials Secret.
Tune `postgresql.instances`, `postgresql.storage`,
`postgresql.nodeSelector`, etc. in an untracked site values file.

To use an external PostgreSQL instead of CNPG, set
`postgresql.enabled=false` and supply `NEREIDSAGE_DATABASE_URL` through
`env`.

## Verify

```bash
helm lint deploy/helm/nereidsage-cloud
helm template nereidsage-cloud deploy/helm/nereidsage-cloud --namespace nereidsage-cloud
kubectl -n nereidsage-cloud rollout status deployment/nereidsage-cloud
kubectl -n nereidsage-cloud get clusters.postgresql.cnpg.io
kubectl -n nereidsage-cloud logs deployment/nereidsage-cloud
```

Callers reach the Service from inside the cluster only, e.g.
`http://nereidsage-cloud.nereidsage-cloud.svc.cluster.local:59752`.

After the first deploy, provision the canonical decision packages with
[`deploy/scripts/provision-decisions.sh`](../../deploy/scripts/provision-decisions.sh)
(`SAGE_BASE_URL` port-forwarded or in-cluster, `SAGE_TOKEN` matching the
API Secret).

## Values

See [`values.yaml`](values.yaml). Operator-specific values belong in an
untracked site values file:

```bash
helm upgrade --install nereidsage-cloud deploy/helm/nereidsage-cloud \
  --namespace nereidsage-cloud -f site-values.yaml
```

## Current limits

- The gate Service has no ingress and no external access by design.
- CNPG backups/PITR are not configured by this chart; the database PVC
  uses the cluster StorageClass.
- EdgeX secret-store authentication remains a hardening item.

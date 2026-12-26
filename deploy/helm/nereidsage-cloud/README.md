# NereidSage cloud gate Helm chart

Deploys the standalone (`NEREIDSAGE_STANDALONE=true`) NereidSage
instance used by NereidPilot as the cloud gate. It runs one replica
on a ReadWriteOnce PVC (embedded SQLite), exposes a ClusterIP-only
Service, and has no EdgeX keeper, no message bus and no external
access. The edge instance remains the EdgeX App Service chart
(`deploy/helm/nereidsage`).

## Install

Create the API token secret:

```bash
kubectl create namespace nereidsage-cloud
kubectl -n nereidsage-cloud create secret generic nereidsage-cloud-api \
  --from-literal=NEREIDSAGE_API_TOKEN="$(openssl rand -hex 32)"
```

Install from the repository's local chart path:

```bash
helm upgrade --install nereidsage-cloud deploy/helm/nereidsage-cloud \
  --namespace nereidsage-cloud \
  --create-namespace
```

## Verify

```bash
helm lint deploy/helm/nereidsage-cloud
helm template nereidsage-cloud deploy/helm/nereidsage-cloud --namespace nereidsage-cloud
kubectl -n nereidsage-cloud rollout status deployment/nereidsage-cloud
```

Callers reach the Service from inside the cluster only, e.g.
`http://nereidsage-cloud.nereidsage-cloud.svc.cluster.local:59752`.

## Values

See [`values.yaml`](values.yaml). Operator-specific values belong in
an untracked site values file:

```bash
helm upgrade --install nereidsage-cloud deploy/helm/nereidsage-cloud \
  --namespace nereidsage-cloud -f site-values.yaml
```

## Current limits

- One replica and one SQLite PVC; no clustering or horizontal scale.
- No ingress and no external access by design.
- EdgeX secret-store authentication remains a hardening item.

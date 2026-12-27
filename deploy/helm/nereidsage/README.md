# NereidSage Helm chart

Deploys NereidSage on Kubernetes/k3s. The chart runs one replica because the
service persists decisions, bindings, audits and migrations in embedded
SQLite. By default the data directory is a pod-local `emptyDir`: the edge
instance is a replica of the cloud gate, and its decisions are restored
from the cloud via the backup/sync API. Set `persistence.type: pvc` only
when the edge node needs durability without re-sync.

EdgeX 4.0 is a prerequisite, not a chart dependency. The cluster must
already provide core-keeper (configuration/registry), core-data,
core-command and the message bus. Cluster-shared EdgeX or certificate
prerequisites are installed separately.

## Install

Create the API token secret:

```bash
kubectl create namespace nereidsage
kubectl -n nereidsage create secret generic nereidsage-api \
  --from-literal=NEREIDSAGE_API_TOKEN="$(openssl rand -hex 32)"
```

Install from the repository's local chart path:

```bash
helm upgrade --install nereidsage deploy/helm/nereidsage \
  --namespace nereidsage \
  --create-namespace
```

If EdgeX runs in another namespace, point the chart at its Service DNS:

```bash
helm upgrade --install nereidsage deploy/helm/nereidsage \
  --namespace nereidsage \
  --set edgex.configProvider=keeper.http://edgex-core-keeper.edgex.svc.cluster.local:59890 \
  --set edgex.coreCommandUrl=http://edgex-core-command.edgex.svc.cluster.local:59882
```

For command actions, create a secret containing the exact environment
variable names referenced by bindings, then mount it with `envFrom`:

```bash
kubectl -n nereidsage create secret generic nereidsage-action-tokens \
  --from-literal=SAGE_CONFIRM_TEMPERATURE='operator-token'

helm upgrade --install nereidsage deploy/helm/nereidsage \
  --namespace nereidsage \
  --set actionTokens.existingSecret=nereidsage-action-tokens
```

A command action is recorded as `blocked` when its token environment variable
is absent; Sage never sends the command in that case. The token is an
arming gate, not a deterministic safety interlock.

## Verify

```bash
helm lint deploy/helm/nereidsage
helm template nereidsage deploy/helm/nereidsage --namespace nereidsage
kubectl -n nereidsage rollout status deployment/nereidsage
kubectl -n nereidsage port-forward svc/nereidsage 59752:59752
curl -s http://127.0.0.1:59752/healthz
```

## Values

See [`values.yaml`](values.yaml) for all options. Operator-specific values
belong in an untracked site values file:

```bash
helm upgrade --install nereidsage deploy/helm/nereidsage \
  --namespace nereidsage -f site-values.yaml
```

[`values-k3s-example.yaml`](values-k3s-example.yaml) contains only
placeholders and an example k3s/Traefik topology; do not commit real secrets
or internal registry hostnames.

## Current limits

- One replica; no clustering or horizontal scale. Edge data is pod-local
  by default (`emptyDir`) and restorable via sync; PVC is opt-in.
- The default configuration targets an EdgeX 4.0 stack with the EdgeX secret
  store disabled. EdgeX secret-store authentication and OpenTelemetry export
  remain hardening work.
- The management API is ClusterIP-only unless ingress is explicitly enabled
  with TLS and an API token.

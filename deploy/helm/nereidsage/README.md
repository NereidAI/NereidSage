# NereidSage Helm chart

Deploys NereidSage on Kubernetes/k3s. The chart runs the EdgeX App Service
as one replica in front of a **bundled single-instance PostgreSQL**
(`postgres:16-alpine` with a RWO PVC and a ClusterIP Service). The edge
database is plain PostgreSQL, not CloudNativePG; the cloud gate uses CNPG.
Edge decisions are restored from the cloud via the backup/sync API. To use
an operator-managed PostgreSQL instead, set `postgres.enabled=false` and
supply `NEREIDSAGE_DATABASE_URL` through `env`.

EdgeX 4.0 is a prerequisite, not a chart dependency. The cluster must
already provide core-keeper (configuration/registry), core-data,
core-command and the message bus. Cluster-shared EdgeX or certificate
prerequisites are installed separately.

## Install

Create the database credentials secret (`kubernetes.io/basic-auth`, keys
`username` and `password`; use a URL-safe password because it is embedded
in the DSN):

```bash
kubectl create namespace nereidsage
kubectl -n nereidsage create secret generic nereidsage-pg-credentials \
  --type=kubernetes.io/basic-auth \
  --from-literal=username=sage \
  --from-literal=password="$(openssl rand -hex 24)"
```

Create the API token secret:

```bash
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

- The bundled database is a single PostgreSQL replica with one RWO PVC;
  there is no replication or automated backup. Re-sync from the cloud via
  the backup/sync API after node or volume loss.
- The default configuration targets an EdgeX 4.0 stack with the EdgeX secret
  store disabled. EdgeX secret-store authentication and OpenTelemetry export
  remain hardening work.
- The management API is ClusterIP-only unless ingress is explicitly enabled
  with TLS and an API token.

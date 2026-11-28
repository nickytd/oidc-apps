# oidc-apps

[![Build](https://github.com/nickytd/oidc-apps/actions/workflows/build.yml/badge.svg)](https://github.com/nickytd/oidc-apps/actions/workflows/build.yml)
[![Release](https://img.shields.io/github/v/release/nickytd/oidc-apps.svg?style=flat)](https://github.com/nickytd/oidc-apps/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/nickytd/oidc-apps)](go.mod)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/nickytd/oidc-apps/badge)](https://securityscorecards.dev/viewer/?uri=github.com/nickytd/oidc-apps)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache--2.0-blue.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/nickytd/oidc-apps.svg)](https://pkg.go.dev/github.com/nickytd/oidc-apps)

## Usage

This controller enhances target deployments and statefulsets with side-car containers for performing OIDC authentication and Kubernetes RBAC authorization for incoming HTTP requests.

Usually applications such as `prometheus` or `grafana` do not offer any security mechanisms and delegate such responsibilities to cluster owners. This controller aims at providing a solution for bringing authentication [(oauth2-proxy)](https://github.com/oauth2-proxy/oauth2-proxy) and authorization [(kube-rbac-proxy)](https://github.com/brancz/kube-rbac-proxy)
layers in front of the targeted workloads, simplifying required configurations in a consistent way.

Targets for enhancement are identified by using labels and/or namespace selectors.
For example:

```yaml
# oidc-apps configuration (supplied via the Helm chart's values)
global:
  oauth2Proxy:
    scope: "openid email profile"
    clientId: "grafana"
    oidcIssuerUrl: "https://oidc.provider.com"
    # PKCE is used when no client secret is set. For a non-PKCE provider, either set
    # clientSecret inline, or reference an existing Secret (holding the value under the
    # "client_secret" key) — the reference takes precedence and keeps the value out of the
    # rendered config:
    # clientSecretRef:
    #   name: grafana-oidc-client-secret
  domainName: "company.org"
  gateway:
    managed: true
    gatewayClassName: envoy
    listeners:
      - name: https
        protocol: HTTPS
        port: 443
        allowedRoutes:
          namespaces:
            from: All
        tls:
          mode: Terminate
          certificateRefs:
            - name: wildcard-tls

targets:
  - name: grafana
    namespaceSelector:
      matchLabels:
        kubernetes.io/metadata.name: monitoring
    labelSelector:
      matchLabels:
        app: grafana
    targetPort: 3000
    targetProtocol: http
    httpRoute:
      create: true
```

![oidc-apps architecture](images/oidc-apps-d2.svg)

## Installation

The controller is distributed as a Helm chart published as an OCI artifact to
`oci://ghcr.io/nickytd/oidc-apps/charts`. Install it with your configuration
(the `global` and `targets` values shown above, plus one of the required
[webhook TLS references](#webhook-tls) described below):

```bash
helm install oidc-apps oci://ghcr.io/nickytd/oidc-apps/charts/oidc-apps \
  --namespace oidc-apps-system --create-namespace \
  --values values.yaml
```

See [charts/oidc-apps/values.yaml](charts/oidc-apps/values.yaml) for all
configurable values.

### Webhook TLS

Configure exactly one of `certificate.issuerRef` or `certificate.secretRef`.
The controller only serves externally provisioned certificates; it does not
generate or renew them. Both modes require cert-manager's cainjector to populate
the webhook CA bundle. Installing the chart without either reference fails
values validation.

To have cert-manager issue and renew the webhook certificate, reference an
existing issuer:

```yaml
certificate:
  issuerRef:
    name: ca-issuer
    kind: ClusterIssuer
    group: cert-manager.io
```

`kind` defaults to `Issuer` and `group` to `cert-manager.io`. A namespaced Issuer
must be in the release namespace. The chart creates a Certificate with the
webhook Service DNS names and uses `<fullname>-webhook-tls-cert` as its Secret.
It never creates an Issuer or ClusterIssuer. Ensure the issuer provides the CA
data needed by cainjector.

Alternatively, use an existing Secret in the release namespace:

```yaml
certificate:
  secretRef:
    name: oidc-apps-webhook-tls
```

The Secret must contain `tls.crt`, `tls.key`, and `ca.crt`, and carry the
annotation `cert-manager.io/allow-direct-injection: "true"`. Its certificate
must cover `<fullname>.<namespace>.svc`. The Secret's owner is responsible for
renewing it; the chart mounts the Secret and configures CA injection without
creating a Certificate.

When upgrading, remove `certificate.create` and `certificate.secretName` from
your values and select one of these modes. Provision an independently managed
issuer or replacement TLS Secret before upgrading. Helm removes the old
chart-managed Issuer; switching to `secretRef` also removes the chart-managed
Certificate. If cert-manager Secret owner references are enabled, deleting that
Certificate can garbage-collect its Secret, so do not simply point `secretRef`
at the old generated Secret. Direct binary deployments must mount the serving
certificate at `--webhook-certs-dir` and remove the obsolete `--use-cert-manager`
and `--webhook-name` flags.

## RBAC Authorization

The kube-rbac-proxy sidecar performs a Kubernetes SubjectAccessReview for each
authenticated request using virtual resource attributes:

- **apiGroup:** `authorization.oidc-apps.io`
- **resource:** `oidc-apps`
- **subresource:** target name (e.g., `grafana`, `prometheus`)
- **verb:** derived from the HTTP method — `get` for `GET`/`HEAD`,
  `create` for `POST`/`PUT`/`PATCH`, etc.

Grant the verbs matching the HTTP methods your users need by binding them to a
ClusterRole:

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: oidc-apps:system:oidc-apps-operators
rules:
  - apiGroups: ["authorization.oidc-apps.io"]
    resources:
      - oidc-apps/grafana
      - oidc-apps/prometheus
    verbs: ["get", "create"]
```

See [example/oidc-apps-rbac.yaml](example/oidc-apps-rbac.yaml) for a complete example.

## Kind Demo

A fully automated local demo using Kind, Dex, and Envoy Gateway is available:

```bash
cd example/kind-setup
./setup.sh
```

See [example/kind-setup/README.md](example/kind-setup/README.md) for details.

## External Dependencies

- [oauth2-proxy](https://github.com/oauth2-proxy/oauth2-proxy)
- [kube-rbac-proxy](https://github.com/brancz/kube-rbac-proxy)

## Release Process

Releases are triggered by pushing a stable `vX.Y.Z` tag — the tag is the single
source of truth (there is no VERSION file):

```bash
git tag v0.0.1
git push origin v0.0.1
```

This runs the [`Release`](.github/workflows/release.yml) workflow, which:

- validates the triggering tag and runs lint, tests, and builds on the event's
  commit before publishing;
- builds per-arch images on native runners;
- assembles `:vX.Y.Z` multi-arch indices for both `oidc-apps` and
  `kube-rbac-proxy` and pushes them to `ghcr.io/nickytd/oidc-apps/`; only the
  highest stable repository tag also updates `:latest`;
- pushes the Helm chart to `oci://ghcr.io/nickytd/oidc-apps/charts` with
  `--version X.Y.Z --app-version vX.Y.Z` after both image manifests succeed;
- creates the GitHub Release.

Releases run only on tag pushes. To retry a failed release, use **Re-run failed
jobs** on its GitHub Actions run; the rerun uses the original tag and commit.
Manual workflow dispatch is not enabled.

The chart `version` (the chart-shape version, distinct from `appVersion`) is
bumped manually in a separate PR when chart values change.

## Feedback and Support

Feedback and contributions are always welcome!

Please report bugs or suggestions as [GitHub issues](https://github.com/nickytd/oidc-apps/issues)

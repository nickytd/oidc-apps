# Kind Demo: oidc-apps with Dex and Grafana

This example demonstrates the oidc-apps controller protecting a Grafana instance
using [Dex](https://dexidp.io/) as the OIDC identity provider and
[Envoy Gateway](https://gateway.envoyproxy.io/) (Gateway API) as the routing entry-point.
[cert-manager](https://cert-manager.io/) supplies and renews the controller's
webhook certificate and injects its CA bundle.

## Architecture

![kind-setup architecture](../../images/example-d2.svg)

The controller injects oauth2-proxy and kube-rbac-proxy sidecars into the Grafana
pod via mutating webhook. An HTTPRoute is automatically created to route traffic
from the gateway to the oauth2-proxy sidecar.

## Prerequisites

- [kind](https://kind.sigs.k8s.io/)
- [kubectl](https://kubernetes.io/docs/tasks/tools/)
- [helm](https://helm.sh/)
- [Docker](https://docs.docker.com/get-docker/)
- [openssl](https://www.openssl.org/)

## Quick Start

```bash
./setup.sh
```

This builds the images, creates the Kind cluster, and deploys all components.
Once complete, access Grafana at:

```
https://grafana-monitoring.127.0.0.1.nip.io
```

Login credentials:
- **Email:** `user@oidc-apps.io`
- **Password:** `<check dex config>`

## What the Setup Does

1. Creates a Kind cluster with a port mapping (host:443 → container:30443)
2. Builds and loads the controller and kube-rbac-proxy images
3. Installs cert-manager v1.21.3 with CRDs, its webhook, and cainjector, and waits
   for readiness
4. Installs Envoy Gateway (provides Gateway API CRDs and data plane)
5. Deploys Dex (OIDC provider) and Grafana
6. Creates self-signed TLS certificates for Dex and `*.127.0.0.1.nip.io`
7. Configures the Dex Gateway and HTTPRoute and sets NodePort 30556
8. Creates the `oidc-apps` namespace and a self-signed webhook Issuer, and waits
   for the Issuer to be ready
9. Installs the oidc-apps controller with the OIDC CA bundle and
   `certificate.issuerRef` pointing to that Issuer
10. Applies RBAC (SubjectAccessReview permissions + user authorization)
11. Waits for the webhook Certificate, injected CA bundle, and controller
12. Patches the managed gateway service to use NodePort 30443
13. Patches CoreDNS so in-cluster pods resolve `*.127.0.0.1.nip.io` to the
    gateway ClusterIP (required for oauth2-proxy ↔ Dex communication)
14. Restarts Grafana to trigger sidecar injection

## Webhook TLS

The chart requires exactly one of `certificate.issuerRef` or
`certificate.secretRef`. This example uses the namespaced Issuer in
[`webhook-issuer.yaml`](webhook-issuer.yaml), which the setup script creates
before installing the chart. The chart creates the `oidc-apps` Certificate;
cert-manager issues and renews the `oidc-apps-webhook-tls-cert` Secret, and
cainjector populates the mutating webhook's CA bundle. The controller loads the
mounted certificate and key; it does not create certificates or manage their CA
bundle.

Keep cert-manager, cainjector, and the Issuer available for certificate renewal
and CA bundle updates. The script waits for these dependencies and the
controller before restarting Grafana to trigger admission. This self-signed
Issuer is for the local demo; use your established Issuer or ClusterIssuer for
other environments.

Dex and gateway TLS remain separate: the setup script creates their
certificates with OpenSSL and supplies the Dex CA bundle to the controller.

## Files

| File                   | Description                                          |
|------------------------|------------------------------------------------------|
| `setup.sh`             | Automated setup script                               |
| `kind-config.yaml`     | Kind cluster configuration with port mapping         |
| `dex.yaml`             | Dex deployment, config, and service                  |
| `grafana.yaml`         | Grafana deployment, service account, and service     |
| `gateway.yaml`         | GatewayClass, Gateway, and Dex HTTPRoute             |
| `webhook-issuer.yaml`  | Namespaced cert-manager Issuer for webhook TLS       |
| `oidc-apps-config.yaml`| oidc-apps controller Helm values (targets, OIDC config) |
| `rbac.yaml`            | RBAC for SubjectAccessReview and user authorization  |

## RBAC Model

The kube-rbac-proxy sidecar performs a SubjectAccessReview for each authenticated
request. The authorization check uses:

- **apiGroup:** `authorization.oidc-apps.io`
- **resource:** `oidc-apps`
- **subresource:** target name (e.g., `grafana`)
- **verb:** `get`
- **namespace:** target namespace

The example grants access to `user@oidc-apps.io` via a ClusterRoleBinding. In
production, bind to a group claim from your OIDC provider instead.

## Cleanup

```bash
kind delete cluster --name oidc-apps
```

// SPDX-FileCopyrightText: 2026 nickytd
// SPDX-License-Identifier: Apache-2.0

package chart

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/yaml"
)

func TestCertificateIssuer(t *testing.T) {
	for _, issuer := range []struct {
		name   string
		values string
		kind   string
		group  string
	}{
		{name: "cluster issuer", values: "kind: ClusterIssuer\n    group: cert-manager.io", kind: "ClusterIssuer", group: "cert-manager.io"},
		{name: "namespaced issuer defaults", kind: "Issuer", group: "cert-manager.io"},
		{name: "external issuer", values: "kind: VaultIssuer\n    group: vault.example.com", kind: "VaultIssuer", group: "vault.example.com"},
	} {
		t.Run(issuer.name, func(t *testing.T) {
			values := "fullnameOverride: webhook-test\nserviceAccount:\n  name: custom-sa\ncertificate:\n  issuerRef:\n    name: ca-issuer\n    " + issuer.values + "\n"
			output, err := renderChart(t, values)
			require.NoError(t, err, string(output))
			resources := decodeResources(t, output)
			require.NotContains(t, resources, "Issuer")
			require.NotContains(t, resources, "ClusterIssuer")
			cert := resources["Certificate"]
			require.Equal(t, "ca-issuer", nested(t, cert, "spec", "issuerRef", "name"))
			require.Equal(t, issuer.kind, nested(t, cert, "spec", "issuerRef", "kind"))
			require.Equal(t, issuer.group, nested(t, cert, "spec", "issuerRef", "group"))
			require.Equal(t, "webhook-test-webhook-tls-cert", nested(t, cert, "spec", "secretName"))
			require.Contains(t, nested(t, cert, "spec", "dnsNames"), "webhook-test.chart-tests.svc")

			webhook := resources["MutatingWebhookConfiguration"]
			require.Equal(t, "chart-tests/webhook-test", webhook.GetAnnotations()["cert-manager.io/inject-ca-from"])
			require.NotContains(t, webhook.GetAnnotations(), "cert-manager.io/inject-ca-from-secret")
			assertDeploymentTLS(t, resources, "webhook-test-webhook-tls-cert")
		})
	}
}

func TestCertificateSecret(t *testing.T) {
	output, err := renderChart(t, "certificate:\n  secretRef:\n    name: existing-tls\n")
	require.NoError(t, err, string(output))
	resources := decodeResources(t, output)
	require.NotContains(t, resources, "Certificate")
	require.NotContains(t, resources, "Issuer")
	webhook := resources["MutatingWebhookConfiguration"]
	require.Equal(t, "chart-tests/existing-tls", webhook.GetAnnotations()["cert-manager.io/inject-ca-from-secret"])
	require.NotContains(t, webhook.GetAnnotations(), "cert-manager.io/inject-ca-from")
	assertDeploymentTLS(t, resources, "existing-tls")
	// The controller no longer manages webhook CA bundles.
	var role rbacv1.ClusterRole
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(resources["ClusterRole"].Object, &role))

	for _, rule := range role.Rules {
		require.NotContains(t, rule.Resources, "mutatingwebhookconfigurations")
	}
}

func TestCertificateSecretNameRemainsString(t *testing.T) {
	for _, name := range []string{"123", "true", "webhook.tls"} {
		t.Run(name, func(t *testing.T) {
			output, err := renderChart(t, "certificate:\n  secretRef:\n    name: '"+name+"'\n")
			require.NoError(t, err, string(output))
			assertDeploymentTLS(t, decodeResources(t, output), name)
		})
	}
}

func TestCertificateRejectsInvalidConfiguration(t *testing.T) {
	cases := map[string]string{
		"neither":                  "certificate: {}\n",
		"removed block":            "certificate: null\n",
		"both":                     "certificate:\n  issuerRef:\n    name: ca-issuer\n  secretRef:\n    name: tls\n",
		"empty issuer":             "certificate:\n  issuerRef: {}\n",
		"empty issuer name":        "certificate:\n  issuerRef:\n    name: ''\n",
		"empty secret":             "certificate:\n  secretRef: {}\n",
		"empty secret name":        "certificate:\n  secretRef:\n    name: ''\n",
		"legacy create":            "certificate:\n  create: true\n  issuerRef:\n    name: ca-issuer\n",
		"legacy secretName":        "certificate:\n  secretName: old-secret\n  secretRef:\n    name: tls\n",
		"cross namespace secret":   "certificate:\n  secretRef:\n    name: tls\n    namespace: other\n",
		"invalid issuer name":      "certificate:\n  issuerRef:\n    name: 'invalid/name'\n",
		"empty issuer with secret": "certificate:\n  issuerRef: {}\n  secretRef:\n    name: tls\n",
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			output, err := renderChart(t, values)
			require.Error(t, err, string(output))
			require.Contains(t, string(output), "certificate")
		})
	}
}

func renderChart(t *testing.T, values string) ([]byte, error) {
	t.Helper()

	helm, err := exec.LookPath("helm")
	if err != nil {
		t.Skip("Helm is required for chart tests; run make test-chart with Helm installed")
	}

	valuesPath := filepath.Join(t.TempDir(), "values.yaml")
	require.NoError(t, os.WriteFile(valuesPath, []byte(values), 0o600))

	return exec.CommandContext(t.Context(), helm, "template", "test", "../../charts/oidc-apps", "--namespace", "chart-tests", "--values", valuesPath).CombinedOutput()
}

func decodeResources(t *testing.T, output []byte) map[string]unstructured.Unstructured {
	t.Helper()

	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(output), 4096)

	resources := map[string]unstructured.Unstructured{}
	for {
		var resource unstructured.Unstructured

		err := decoder.Decode(&resource)
		if err == io.EOF {
			break
		}

		require.NoError(t, err)

		if resource.GetKind() != "" {
			resources[resource.GetKind()] = resource
		}
	}

	return resources
}

func nested(t *testing.T, resource unstructured.Unstructured, fields ...string) any {
	t.Helper()

	value, found, err := unstructured.NestedFieldNoCopy(resource.Object, fields...)
	require.NoError(t, err)
	require.True(t, found, "missing field %v in %s", fields, resource.GetKind())

	return value
}

func assertDeploymentTLS(t *testing.T, resources map[string]unstructured.Unstructured, secret string) {
	t.Helper()

	var deployment appsv1.Deployment
	require.NoError(t, runtime.DefaultUnstructuredConverter.FromUnstructured(resources["Deployment"].Object, &deployment))

	pod := deployment.Spec.Template.Spec
	for _, arg := range pod.Containers[0].Args {
		require.NotContains(t, arg, "use-cert-manager")
		require.NotContains(t, arg, "webhook-name")
	}

	for _, volume := range pod.Volumes {
		if volume.Name == "certs" {
			require.Nil(t, volume.EmptyDir)
			require.NotNil(t, volume.Projected)
			require.Equal(t, secret, volume.Projected.Sources[0].Secret.Name)

			return
		}
	}

	t.Fatal("missing certs volume")
}

// SPDX-FileCopyrightText: 2026 nickytd
// SPDX-License-Identifier: Apache-2.0

package oidcapps

import (
	"testing"

	. "github.com/onsi/gomega"
	"github.com/spf13/pflag"
)

func TestAddFlags(t *testing.T) {
	g := NewWithT(t)

	o := &Options{}
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	o.AddFlags(flagSet)

	// Test parsing the flag
	err := flagSet.Parse([]string{"--config=test-config.yaml", "--webhook-certs-dir=/etc/webhook/certs"})
	g.Expect(err).NotTo(HaveOccurred())
	g.Expect(o.controllerConfigPath).To(Equal("test-config.yaml"))
	g.Expect(o.webhookCertsDir).To(Equal("/etc/webhook/certs"))
}

func TestAddFlagsRejectCertificateManagementOptions(t *testing.T) {
	for _, flag := range []string{"--use-cert-manager=true", "--use-cert-manager=false", "--webhook-name=controller"} {
		t.Run(flag, func(t *testing.T) {
			g := NewWithT(t)
			o := &Options{}
			flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
			o.AddFlags(flagSet)

			err := flagSet.Parse([]string{flag})
			g.Expect(err).To(MatchError(ContainSubstring("unknown flag")))
		})
	}
}

func TestAddFlagsDefaults(t *testing.T) {
	g := NewWithT(t)

	o := &Options{}
	flagSet := pflag.NewFlagSet("test", pflag.ContinueOnError)
	o.AddFlags(flagSet)

	// Parse with no arguments to get defaults
	err := flagSet.Parse([]string{})
	g.Expect(err).NotTo(HaveOccurred())

	// Check defaults are applied after parsing
	g.Expect(o.controllerConfigPath).To(Equal("extension-config.yaml"))
	g.Expect(o.webhookPort).To(Equal(10250))
	g.Expect(o.metricsPort).To(Equal(8080))
	g.Expect(o.webhookCertsDir).To(Equal("./certs"))
}

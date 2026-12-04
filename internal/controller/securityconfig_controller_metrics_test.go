package controller_test

import (
	"context"
	"fmt"

	"github.com/kartverket/accesserator/api/v1alpha"
	"github.com/kartverket/accesserator/pkg/metrics"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const securityConfigInfoMetric = "accesserator_securityconfig_info"

var _ = Describe("SecurityConfig metrics collector", func() {
	const (
		securityConfigName      = "metrics-test-security-config"
		securityConfigNamespace = "metrics-test-ns"
		applicationName         = "metrics-test-app"
	)

	// seriesFor returns the label sets of all accesserator_securityconfig_info series for a SecurityConfig name.
	seriesFor := func(name string) []map[string]string {
		mfs, err := ctrlmetrics.Registry.Gather()
		Expect(err).NotTo(HaveOccurred())

		var series []map[string]string
		for _, mf := range mfs {
			if mf.GetName() != securityConfigInfoMetric {
				continue
			}
			for _, m := range mf.GetMetric() {
				labels := map[string]string{}
				for _, l := range m.GetLabel() {
					labels[l.GetName()] = l.GetValue()
				}
				if labels["name"] == name {
					series = append(series, labels)
				}
			}
		}
		return series
	}

	// startCollector runs the collector the same way the manager does. Its first refresh happens immediately.
	startCollector := func() context.CancelFunc {
		collectorCtx, cancelCollector := context.WithCancel(ctx)
		go func() {
			defer GinkgoRecover()
			Expect(metrics.NewCollector(k8sClient).Start(collectorCtx)).To(Succeed())
		}()
		return cancelCollector
	}

	createSecurityConfig := func(name string, spec v1alpha.SecurityConfigSpec) *v1alpha.SecurityConfig {
		securityConfig := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: securityConfigNamespace},
			Spec:       spec,
		}
		Expect(k8sClient.Create(ctx, securityConfig)).To(Succeed())
		DeferCleanup(func() {
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, securityConfig))).To(Succeed())
		})
		return securityConfig
	}

	BeforeEach(func() {
		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				Name:   securityConfigNamespace,
				Labels: map[string]string{"team": "test-team"},
			},
		}
		if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(ns), ns); err != nil {
			Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		}
	})

	It("should expose one series per enabled feature", func() {
		createSecurityConfig(securityConfigName, v1alpha.SecurityConfigSpec{
			ApplicationRef: applicationName,
			Tokenx:         &v1alpha.TokenXSpec{Enabled: true},
			EntraID:        &v1alpha.EntraIDSpec{Enabled: true},
			Maskinporten:   &v1alpha.MaskinportenSpec{Enabled: false},
		})

		cancelCollector := startCollector()
		DeferCleanup(cancelCollector)

		expected := func(feature string) map[string]string {
			return map[string]string{
				"name":        securityConfigName,
				"namespace":   securityConfigNamespace,
				"application": applicationName,
				"owner":       "test-team",
				"state":       "",
				"feature":     feature,
			}
		}
		Eventually(func() []map[string]string { return seriesFor(securityConfigName) }).
			Should(ConsistOf(expected("tokenx"), expected("entraid")))
	})

	It("should report an empty feature when no capability is enabled", func() {
		name := fmt.Sprintf("%s-empty", securityConfigName)
		createSecurityConfig(name, v1alpha.SecurityConfigSpec{ApplicationRef: applicationName})

		cancelCollector := startCollector()
		DeferCleanup(cancelCollector)

		Eventually(func() []map[string]string { return seriesFor(name) }).
			Should(ConsistOf(HaveKeyWithValue("feature", "")))
	})

	It("should drop the series of a deleted SecurityConfig", func() {
		name := fmt.Sprintf("%s-del", securityConfigName)
		securityConfig := createSecurityConfig(name, v1alpha.SecurityConfigSpec{
			ApplicationRef: applicationName,
			Tokenx:         &v1alpha.TokenXSpec{Enabled: true},
		})

		cancelFirstCollector := startCollector()
		Eventually(func() []map[string]string { return seriesFor(name) }).ShouldNot(BeEmpty())
		cancelFirstCollector()

		Expect(k8sClient.Delete(ctx, securityConfig)).To(Succeed())

		// A fresh collector rebuilds the metric from scratch in its first refresh, as a later tick would.
		cancelSecondCollector := startCollector()
		DeferCleanup(cancelSecondCollector)
		Eventually(func() []map[string]string { return seriesFor(name) }).Should(BeEmpty())
	})
})

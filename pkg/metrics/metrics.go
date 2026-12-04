package metrics

import (
	"context"
	"time"

	"github.com/kartverket/accesserator/api/v1alpha"
	"github.com/kartverket/accesserator/pkg/log"
	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/metrics"
)

const (
	collectorInterval = 30 * time.Second
	teamLabel         = "team"
)

var (
	securityConfigInfo = prometheus.NewGaugeVec(
		prometheus.GaugeOpts{
			Name:      "info",
			Namespace: "accesserator",
			Subsystem: "securityconfig",
			Help: "SecurityConfig info: 1 per SecurityConfig and enabled feature with labels name, namespace, " +
				"state, owner, feature, application",
		},
		[]string{"name", "namespace", "state", "owner", "feature", "application"},
	)
	logger = log.Logger{Logger: ctrl.Log.WithName("metrics")}
)

func MustRegister() {
	metrics.Registry.MustRegister(securityConfigInfo)
}

// NewCollector returns a runnable that periodically rebuilds the SecurityConfig info metric.
// It is only run by the elected leader, so the metric is only populated on one replica.
func NewCollector(k8sClient client.Client) manager.Runnable {
	return manager.RunnableFunc(func(ctx context.Context) error {
		t := time.NewTicker(collectorInterval)
		defer t.Stop()
		for {
			refresh(ctx, k8sClient)
			select {
			case <-ctx.Done():
				return nil
			case <-t.C:
			}
		}
	})
}

func refresh(ctx context.Context, k8sClient client.Client) {
	var securityConfigs v1alpha.SecurityConfigList
	if err := k8sClient.List(ctx, &securityConfigs); err != nil {
		logger.Error(err, "failed listing SecurityConfigs, keeping previous metrics")
		return
	}

	securityConfigInfo.Reset()
	for _, sc := range securityConfigs.Items {
		RefreshSecurityConfigInfo(ctx, k8sClient, sc)
	}
}

// RefreshSecurityConfigInfo sets the info metric for the given SecurityConfig, one series per enabled feature.
func RefreshSecurityConfigInfo(ctx context.Context, k8sClient client.Client, sc v1alpha.SecurityConfig) {
	var namespace corev1.Namespace
	_ = k8sClient.Get(ctx, client.ObjectKey{Name: sc.Namespace}, &namespace)

	DeleteSecurityConfigInfo(client.ObjectKeyFromObject(&sc))
	for _, feature := range enabledFeatures(sc.Spec) {
		securityConfigInfo.WithLabelValues(
			sc.Name,
			sc.Namespace,
			string(sc.Status.Phase),
			namespace.Labels[teamLabel],
			feature,
			string(sc.Spec.ApplicationRef),
		).Set(1)
	}
}

// DeleteSecurityConfigInfo removes all info metric series for the given SecurityConfig.
func DeleteSecurityConfigInfo(namespacedName types.NamespacedName) {
	securityConfigInfo.DeletePartialMatch(map[string]string{
		"name":      namespacedName.Name,
		"namespace": namespacedName.Namespace,
	})
}

// enabledFeatures returns the names of the capabilities enabled in the spec.
// A SecurityConfig without any enabled capability is reported with an empty feature.
func enabledFeatures(spec v1alpha.SecurityConfigSpec) []string {
	var features []string
	add := func(enabled bool, name string) {
		if enabled {
			features = append(features, name)
		}
	}
	add(spec.Tokenx != nil && spec.Tokenx.Enabled, "tokenx")
	add(spec.Maskinporten != nil && spec.Maskinporten.Enabled, "maskinporten")
	add(spec.EntraID != nil && spec.EntraID.Enabled, "entraid")
	add(spec.Idporten != nil && spec.Idporten.Enabled, "idporten")
	add(spec.Ansattporten != nil && spec.Ansattporten.Enabled, "ansattporten")
	add(spec.Opa != nil && spec.Opa.Enabled, "opa")
	if len(features) == 0 {
		features = append(features, "")
	}
	return features
}

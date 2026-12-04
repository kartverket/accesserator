/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/kartverket/accesserator/internal/webhook/pods"
	"github.com/kartverket/accesserator/internal/webhook/securityconfigs"
	"github.com/kartverket/accesserator/pkg/config"
	"github.com/kartverket/accesserator/pkg/metrics"
	"github.com/kartverket/accesserator/pkg/model"
	"github.com/kartverket/accesserator/pkg/utilities"
	"github.com/kartverket/accesserator/pkg/validation"
	"github.com/kartverket/skiperator/api/v1alpha1"
	naisiov1 "github.com/nais/liberator/pkg/apis/nais.io/v1"
	istionetworkingv1 "istio.io/client-go/pkg/apis/networking/v1"
	istioclientgov1alpha3 "istio.io/client-go/pkg/apis/networking/v1alpha3"

	// Import all Kubernetes client auth plugins (e.g. Azure, GCP, OIDC, etc.)
	// to ensure that exec-entrypoint and run can make use of them.
	_ "k8s.io/client-go/plugin/pkg/client/auth"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/metrics/filters"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	accesseratorv1alpha "github.com/kartverket/accesserator/api/v1alpha"
	"github.com/kartverket/accesserator/internal/controller"
	// +kubebuilder:scaffold:imports
)

const ValidateAndLoadAdditionalOpaBundleTimeout = time.Second * 30

var (
	scheme   = runtime.NewScheme()
	setupLog = ctrl.Log.WithName("setup")
)

func init() {
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))

	utilruntime.Must(v1alpha1.AddToScheme(scheme))
	utilruntime.Must(accesseratorv1alpha.AddToScheme(scheme))
	utilruntime.Must(naisiov1.AddToScheme(scheme))
	utilruntime.Must(istionetworkingv1.AddToScheme(scheme))
	utilruntime.Must(istioclientgov1alpha3.AddToScheme(scheme))
	// +kubebuilder:scaffold:scheme
}

// nolint:gocyclo
func main() {
	var metricsAddr string
	var metricsCertPath, metricsCertName, metricsCertKey string
	var webhookCertPath, webhookCertName, webhookCertKey string
	var enableLeaderElection bool
	var probeAddr string
	var secureMetrics bool
	var enableHTTP2 bool
	var tlsOpts []func(*tls.Config)
	var isDeployment bool
	flag.BoolVar(&isDeployment, "deployment", false, "Whether the application is running in deployment mode.")
	flag.StringVar(&metricsAddr, "metrics-bind-address", "0", "The address the metrics endpoint binds to. "+
		"Use :8443 for HTTPS or :8080 for HTTP, or leave as 0 to disable the metrics service.")
	flag.StringVar(&probeAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.BoolVar(&enableLeaderElection, "leader-elect", false,
		"Enable leader election for controller manager. "+
			"Enabling this will ensure there is only one active controller manager.")
	flag.BoolVar(&secureMetrics, "metrics-secure", true,
		"If set, the metrics endpoint is served securely via HTTPS. Use --metrics-secure=false to use HTTP instead.")
	flag.StringVar(&webhookCertPath, "webhook-cert-path", "", "The directory that contains the webhook certificate.")
	flag.StringVar(&webhookCertName, "webhook-cert-name", "tls.crt", "The name of the webhook certificate file.")
	flag.StringVar(&webhookCertKey, "webhook-cert-key", "tls.key", "The name of the webhook key file.")
	flag.StringVar(&metricsCertPath, "metrics-cert-path", "",
		"The directory that contains the metrics server certificate.")
	flag.StringVar(&metricsCertName, "metrics-cert-name", "tls.crt", "The name of the metrics server certificate file.")
	flag.StringVar(&metricsCertKey, "metrics-cert-key", "tls.key", "The name of the metrics server key file.")
	flag.BoolVar(&enableHTTP2, "enable-http2", false,
		"If set, HTTP/2 will be enabled for the metrics and webhook servers")
	opts := zap.Options{
		Development: true,
	}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	// if the enable-http2 flag is false (the default), http/2 should be disabled
	// due to its vulnerabilities. More specifically, disabling http/2 will
	// prevent from being vulnerable to the HTTP/2 Stream Cancellation and
	// Rapid Reset CVEs. For more information see:
	// - https://github.com/advisories/GHSA-qppj-fm5r-hxr3
	// - https://github.com/advisories/GHSA-4374-p667-p6c8
	disableHTTP2 := func(c *tls.Config) {
		setupLog.Info("disabling http/2")
		c.NextProtos = []string{"http/1.1"}
	}

	if !enableHTTP2 {
		tlsOpts = append(tlsOpts, disableHTTP2)
	}

	// Initial webhook TLS options
	webhookTLSOpts := tlsOpts
	webhookServerOptions := webhook.Options{
		TLSOpts: webhookTLSOpts,
	}

	if len(webhookCertPath) > 0 {
		setupLog.Info("Initializing webhook certificate watcher using provided certificates",
			"webhook-cert-path", webhookCertPath, "webhook-cert-name", webhookCertName, "webhook-cert-key", webhookCertKey)

		webhookServerOptions.CertDir = webhookCertPath
		webhookServerOptions.CertName = webhookCertName
		webhookServerOptions.KeyName = webhookCertKey
	}

	webhookServer := webhook.NewServer(webhookServerOptions)

	// Metrics endpoint is enabled in 'config/default/kustomization.yaml'. The Metrics options configure the server.
	// More info:
	// - https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.4/pkg/metrics/server
	// - https://book.kubebuilder.io/reference/metrics.html
	metricsServerOptions := metricsserver.Options{
		BindAddress:   metricsAddr,
		SecureServing: secureMetrics,
		TLSOpts:       tlsOpts,
	}

	if secureMetrics {
		// FilterProvider is used to protect the metrics endpoint with authn/authz.
		// These configurations ensure that only authorized users and service accounts
		// can access the metrics endpoint. The RBAC are configured in 'config/rbac/kustomization.yaml'. More info:
		// https://pkg.go.dev/sigs.k8s.io/controller-runtime@v0.22.4/pkg/metrics/filters#WithAuthenticationAndAuthorization
		metricsServerOptions.FilterProvider = filters.WithAuthenticationAndAuthorization
	}

	// If the certificate is not specified, controller-runtime will automatically
	// generate self-signed certificates for the metrics server. While convenient for development and testing,
	// this setup is not recommended for production.
	//
	// TODO(user): If you enable certManager, uncomment the following lines:
	// - [METRICS-WITH-CERTS] at config/default/kustomization.yaml to generate and use certificates
	// managed by cert-manager for the metrics server.
	// - [PROMETHEUS-WITH-CERTS] at config/prometheus/kustomization.yaml for TLS certification.
	if len(metricsCertPath) > 0 {
		setupLog.Info("Initializing metrics certificate watcher using provided certificates",
			"metrics-cert-path", metricsCertPath, "metrics-cert-name", metricsCertName, "metrics-cert-key", metricsCertKey)

		metricsServerOptions.CertDir = metricsCertPath
		metricsServerOptions.CertName = metricsCertName
		metricsServerOptions.KeyName = metricsCertKey
	}

	metrics.MustRegister()

	kubeconfig := ctrl.GetConfigOrDie()

	// if !isDeployment && !strings.Contains(kubeconfig.Host, "https://127.0.0.1") {
	// 	setupLog.Info("Try to start Accesserator with non-local Kubecontext. Exiting to prevent havoc.")
	// 	os.Exit(1)
	// }

	setupLog.Info(fmt.Sprintf("Starting Accesserator using Kube API server at %s", kubeconfig.Host))

	mgr, err := ctrl.NewManager(kubeconfig, ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsServerOptions,
		WebhookServer:          webhookServer,
		HealthProbeBindAddress: probeAddr,
		LeaderElection:         enableLeaderElection,
		LeaderElectionID:       "ea93bf51.kartverket.no",
		// LeaderElectionReleaseOnCancel defines if the leader should step down voluntarily
		// when the Manager ends. This requires the binary to immediately end when the
		// Manager is stopped, otherwise, this setting is unsafe. Setting this significantly
		// speeds up voluntary leader transitions as the new leader don't have to wait
		// LeaseDuration time first.
		//
		// In the default scaffold provided, the program ends immediately after
		// the manager stops, so would be fine to enable this option. However,
		// if you are doing or is intended to do any operation such as perform cleanups
		// after the manager stops then its usage might be unsafe.
		// LeaderElectionReleaseOnCancel: true,
	})
	if err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	if configLoadErr := config.Load(); configLoadErr != nil {
		setupLog.Error(configLoadErr, "unable to load config")
		os.Exit(1)
	}

	// Initialize public good and GitHub Sigstore trsuetd material used to verify SLSA provenance attestations.
	_, initPublicGoodTrustedRootErr := utilities.PublicTrustedRoot(config.Get().SigstoreTufCachePath)
	if initPublicGoodTrustedRootErr != nil {
		setupLog.Error(
			initPublicGoodTrustedRootErr,
			"unable to initialize public good trusted root for Sigstore bundle verification",
		)
		os.Exit(1)
	}

	_, initGitHubTrustedRootErr := utilities.GitHubTrustedRoot(config.Get().SigstoreTufCachePath)
	if initGitHubTrustedRootErr != nil {
		setupLog.Error(initGitHubTrustedRootErr, "unable to initialize GitHub trusted root for Sigstore bundle verification")
		os.Exit(1)
	}

	// Validate and load additional OPA bundles configured via environment variables.
	if config.Get().OpaSelfAuthorizationBundle != nil {
		ctx, cancel := context.WithTimeout(context.Background(), ValidateAndLoadAdditionalOpaBundleTimeout)
		if additionalOpaBundlesErr := validateAndLoadSelfAuthorizationBundle(
			ctx,
			*config.Get().OpaSelfAuthorizationBundle,
		); additionalOpaBundlesErr != nil {
			setupLog.Error(additionalOpaBundlesErr, "unable to initialize self authorization OPA bundles")
			os.Exit(1)
		}
		cancel()
	}

	if mgrErr := (&controller.SecurityConfigReconciler{
		Client:   mgr.GetClient(),
		Scheme:   mgr.GetScheme(),
		Recorder: mgr.GetEventRecorder("securityconfig-controller"),
	}).SetupWithManager(mgr); mgrErr != nil {
		setupLog.Error(mgrErr, "unable to create controller", "controller", "SecurityConfig")
		os.Exit(1)
	}
	// nolint:goconst
	if os.Getenv("ENABLE_WEBHOOKS") != "false" {
		if webhookErr := pods.SetupPodWebhookWithManager(mgr); webhookErr != nil {
			setupLog.Error(webhookErr, "unable to create webhook", "webhook", "Pod")
			os.Exit(1)
		}
		if webhookErr := securityconfigs.SetupSecurityConfigWebhookWithManager(mgr); webhookErr != nil {
			setupLog.Error(webhookErr, "unable to create webhook", "webhook", "SecurityConfig")
			os.Exit(1)
		}
	}
	if addCollectorErr := mgr.Add(metrics.NewCollector(mgr.GetClient())); addCollectorErr != nil {
		setupLog.Error(addCollectorErr, "unable to add SecurityConfig metrics collector")
		os.Exit(1)
	}
	// +kubebuilder:scaffold:builder

	if healthErr := mgr.AddHealthzCheck("healthz", healthz.Ping); healthErr != nil {
		setupLog.Error(healthErr, "unable to set up health check")
		os.Exit(1)
	}
	if readyErr := mgr.AddReadyzCheck("readyz", healthz.Ping); readyErr != nil {
		setupLog.Error(readyErr, "unable to set up ready check")
		os.Exit(1)
	}

	setupLog.Info("starting manager")
	if startErr := mgr.Start(ctrl.SetupSignalHandler()); startErr != nil {
		setupLog.Error(startErr, "problem running manager")
		os.Exit(1)
	}
}

func validateAndLoadSelfAuthorizationBundle(
	ctx context.Context,
	selfAuthorizationBundle model.OpaBundle,
) error {
	if opaBundleValidateErr := validation.ValidateBundleUrlPrefixes(
		[]model.OpaBundle{selfAuthorizationBundle},
	); opaBundleValidateErr != nil {
		return opaBundleValidateErr
	}
	if opaBundleVerifyErr := validation.VerifyBundleSource(
		ctx,
		validation.DefaultAttestationFetcher{},
		config.CredStore,
		selfAuthorizationBundle,
	); opaBundleVerifyErr != nil {
		return fmt.Errorf(
			"failed to verify source for configured self authorization OPA bundle %s: %w",
			selfAuthorizationBundle.URL,
			opaBundleVerifyErr,
		)
	}
	ociRepoAndDigest, resolveErr := utilities.ResolveOciRepositoryAndDigest(
		ctx,
		config.CredStore,
		selfAuthorizationBundle.URL,
	)
	if resolveErr != nil {
		return fmt.Errorf(
			"failed to resolve repository and digest for OPA bundle %s: %w",
			selfAuthorizationBundle.URL,
			resolveErr,
		)
	}
	opaBundleAsBinaryData, fetchOpaBundleErr := utilities.FetchLayerMatchingMediaType(
		ctx,
		*ociRepoAndDigest,
		utilities.OpaBundleLayerMediaType,
	)
	if fetchOpaBundleErr != nil {
		return fmt.Errorf(
			"failed to fetch OPA bundle layer for %s: %w",
			selfAuthorizationBundle.URL,
			fetchOpaBundleErr,
		)
	}
	config.OpaSelfAuthorizationBundleBinaryData[selfAuthorizationBundle.Name] = opaBundleAsBinaryData
	return nil
}

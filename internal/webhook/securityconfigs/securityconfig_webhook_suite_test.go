package securityconfigs_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kartverket/accesserator/api/v1alpha"
	"github.com/kartverket/accesserator/internal/webhook/pods"
	"github.com/kartverket/accesserator/internal/webhook/securityconfigs"
	"github.com/kartverket/accesserator/pkg/config"
	"github.com/kartverket/skiperator/api/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/kustomize/api/krusty"
	"sigs.k8s.io/kustomize/kyaml/filesys"
	"sigs.k8s.io/yaml"
	// +kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

const allowedBundleURLPrefixes = "http://bundle-source"

var (
	ctx       context.Context
	cancel    context.CancelFunc
	k8sClient client.Client
	cfg       *rest.Config
	testEnv   *envtest.Environment
)

func TestAPIs(t *testing.T) {
	RegisterFailHandler(Fail)

	RunSpecs(t, "SecurityConfig Webhook Suite")
}

var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	ctx, cancel = context.WithCancel(context.TODO())

	Expect(corev1.AddToScheme(scheme.Scheme)).To(Succeed())
	Expect(v1alpha.AddToScheme(scheme.Scheme)).To(Succeed())
	Expect(v1alpha1.AddToScheme(scheme.Scheme)).To(Succeed())

	// Load environment variables
	Expect(os.Setenv("ACCESSERATOR_RUNS_IN_PRODUCTION", "false")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_CLUSTER_NAME", "test-cluster")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_TOKENX_NAMESPACE", "test-namespace")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_TEXAS_IMAGE_TAG", "a-random-tag")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_TEXAS_IMAGE_SHA", "a-random-sha")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_ENTRA_TENANT_ID", "a-random-uuid")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_TOKENX_ENABLED", "true")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_OPA_ENABLED", "true")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_OPA_IMAGE_TAG", "a-random-tag")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_OPA_IMAGE_SHA", "a-random-sha")).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_OPA_ALLOWED_BUNDLE_REGISTRY_URL_PREFIXES", allowedBundleURLPrefixes)).To(Succeed())
	Expect(os.Setenv("ACCESSERATOR_OPA_ALLOWED_BUNDLE_SIGNATURE_SOURCE_ORGS", "kartverket")).To(Succeed())
	Expect(config.Load()).To(Succeed())

	var err error
	mutatingWebhooks, validatingWebhooks, err := buildWebhookConfigurationsWithKustomize()
	Expect(err).NotTo(HaveOccurred())

	// +kubebuilder:scaffold:scheme

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "..", "..", "config", "crd", "bases"),
			filepath.Join("..", "..", "..", "hack", "crd", "bases"),
		},
		ErrorIfCRDPathMissing: true,

		WebhookInstallOptions: envtest.WebhookInstallOptions{
			MutatingWebhooks:   mutatingWebhooks,
			ValidatingWebhooks: validatingWebhooks,
		},
	}

	// Retrieve the first found binary directory to allow running tests from IDEs
	if getFirstFoundEnvTestBinaryDir() != "" {
		testEnv.BinaryAssetsDirectory = getFirstFoundEnvTestBinaryDir()
	}

	// cfg is defined in this file globally.
	cfg, err = testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	// start webhook server using Manager.
	webhookInstallOptions := &testEnv.WebhookInstallOptions
	mgr, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme.Scheme,
		WebhookServer: webhook.NewServer(webhook.Options{
			Host:    webhookInstallOptions.LocalServingHost,
			Port:    webhookInstallOptions.LocalServingPort,
			CertDir: webhookInstallOptions.LocalServingCertDir,
		}),
		LeaderElection: false,
		Metrics:        metricsserver.Options{BindAddress: "0"},
	})
	Expect(err).NotTo(HaveOccurred())

	err = pods.SetupPodWebhookWithManager(mgr)
	Expect(err).NotTo(HaveOccurred())
	err = securityconfigs.SetupSecurityConfigWebhookWithManager(mgr)
	Expect(err).NotTo(HaveOccurred())

	// +kubebuilder:scaffold:webhook

	go func() {
		defer GinkgoRecover()
		err = mgr.Start(ctx)
		Expect(err).NotTo(HaveOccurred())
	}()

	// wait for the webhook server to get ready.
	dialer := &net.Dialer{Timeout: time.Second}
	addrPort := fmt.Sprintf("%s:%d", webhookInstallOptions.LocalServingHost, webhookInstallOptions.LocalServingPort)
	Eventually(func() error {
		conn, err := tls.DialWithDialer(dialer, "tcp", addrPort, &tls.Config{InsecureSkipVerify: true})
		if err != nil {
			return err
		}

		return conn.Close()
	}).Should(Succeed())
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")
	cancel()
	err := testEnv.Stop()
	Expect(err).NotTo(HaveOccurred())
})

// getFirstFoundEnvTestBinaryDir locates the first binary in the specified path.
// ENVTEST-based tests depend on specific binaries, usually located in paths set by
// controller-runtime. When running tests directly (e.g., via an IDE) without using
// mise tasks, the 'BinaryAssetsDirectory' must be explicitly configured.
//
// This function streamlines the process by finding the required binaries, similar to
// setting the 'KUBEBUILDER_ASSETS' environment variable. To ensure the binaries are
// properly set up, run 'mise run envtest' beforehand.
func getFirstFoundEnvTestBinaryDir() string {
	basePath := filepath.Join("..", "..", "..", "bin", "k8s")
	entries, err := os.ReadDir(basePath)
	if err != nil {
		logf.Log.Error(err, "Failed to read directory", "path", basePath)
		return ""
	}
	for _, entry := range entries {
		if entry.IsDir() {
			return filepath.Join(basePath, entry.Name())
		}
	}
	return ""
}

// buildWebhookConfigurationsWithKustomize builds config/webhook with Kustomize, like it is deployed, so the tests run
// against the namespace selectors and object conditions added by its patches.
func buildWebhookConfigurationsWithKustomize() (
	[]*admissionregistrationv1.MutatingWebhookConfiguration,
	[]*admissionregistrationv1.ValidatingWebhookConfiguration,
	error,
) {
	resources, err := krusty.MakeKustomizer(krusty.MakeDefaultOptions()).
		Run(filesys.MakeFsOnDisk(), filepath.Join("..", "..", "..", "config", "webhook"))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to build config/webhook with kustomize: %w", err)
	}

	var mutatingWebhooks []*admissionregistrationv1.MutatingWebhookConfiguration
	var validatingWebhooks []*admissionregistrationv1.ValidatingWebhookConfiguration
	for _, resource := range resources.Resources() {
		manifest, err := resource.AsYAML()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to render %s: %w", resource.CurId(), err)
		}
		switch resource.GetKind() {
		case "MutatingWebhookConfiguration":
			webhookConfiguration := &admissionregistrationv1.MutatingWebhookConfiguration{}
			if err := yaml.Unmarshal(manifest, webhookConfiguration); err != nil {
				return nil, nil, fmt.Errorf("failed to decode %s: %w", resource.CurId(), err)
			}
			mutatingWebhooks = append(mutatingWebhooks, webhookConfiguration)
		case "ValidatingWebhookConfiguration":
			webhookConfiguration := &admissionregistrationv1.ValidatingWebhookConfiguration{}
			if err := yaml.Unmarshal(manifest, webhookConfiguration); err != nil {
				return nil, nil, fmt.Errorf("failed to decode %s: %w", resource.CurId(), err)
			}
			validatingWebhooks = append(validatingWebhooks, webhookConfiguration)
		}
	}

	return mutatingWebhooks, validatingWebhooks, nil
}

// These are integration-style tests that exercise webhook wiring through the apiserver.
// We split them into mutating vs validating invocation to make intent and failures clearer.

var _ = Describe("SecurityConfig validating webhook", func() {
	It("blocks creation of a SecurityConfig with invalid OPA bundle URLs", func() {
		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "securityconfig-invalid-opa-bundle-url-",
			},
		}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, ns) })

		securityConfig := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "security-config",
				Namespace: ns.Name,
			},
			Spec: v1alpha.SecurityConfigSpec{
				ApplicationRef: "myapp",
				Opa: &v1alpha.OpenPolicyAgentSpec{
					Enabled: true,
					BundleURLs: []v1alpha.BundleSource{
						{
							Name: "authz-bundle",
							URL:  "http://not-allowed/bundle:latest",
						},
					},
				},
			},
		}

		err := k8sClient.Create(ctx, securityConfig)

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("bundle URLs are not allowed"))
		Expect(err.Error()).To(ContainSubstring("http://not-allowed/bundle:latest"))

		securityConfig.Spec.Opa.BundleURLs = []v1alpha.BundleSource{
			{
				Name: "authz-bundle",
				URL:  allowedBundleURLPrefixes + "/bundle:latest",
			},
		}
		Expect(k8sClient.Create(ctx, securityConfig)).To(Succeed())
	})

	It("blocks creation of a SecurityConfig with 'spec.tokenx' defined when ACCESSERATOR_TOKENX_ENABLED is false", func() {
		Expect(os.Setenv("ACCESSERATOR_TOKENX_ENABLED", "false")).To(Succeed())
		Expect(config.Load()).To(Succeed())

		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "securityconfig-tokenx-disabled",
			},
		}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		DeferCleanup(func() {
			_ = k8sClient.Delete(ctx, ns)
			Expect(os.Setenv("ACCESSERATOR_TOKENX_ENABLED", "true")).To(Succeed())
			Expect(config.Load()).To(Succeed())
		})

		securityConfig := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "security-config",
				Namespace: ns.Name,
			},
			Spec: v1alpha.SecurityConfigSpec{
				ApplicationRef: "myapp",
				Tokenx: &v1alpha.TokenXSpec{
					Enabled: true,
				},
			},
		}

		err := k8sClient.Create(ctx, securityConfig)

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("TokenX is not enabled on this cluster and 'spec.tokenx' can therefore not be set"))
	})

	It("blocks creation of a SecurityConfig with 'spec.opa' defined when ACCESSERATOR_OPA_ENABLED is false", func() {
		Expect(os.Setenv("ACCESSERATOR_OPA_ENABLED", "false")).To(Succeed())
		Expect(config.Load()).To(Succeed())

		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{
				GenerateName: "securityconfig-opa-disabled",
			},
		}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		DeferCleanup(func() {
			_ = k8sClient.Delete(ctx, ns)
			Expect(os.Setenv("ACCESSERATOR_OPA_ENABLED", "true")).To(Succeed())
			Expect(config.Load()).To(Succeed())
		})

		securityConfig := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "security-config",
				Namespace: ns.Name,
			},
			Spec: v1alpha.SecurityConfigSpec{
				ApplicationRef: "myapp",
				Opa: &v1alpha.OpenPolicyAgentSpec{
					Enabled: true,
					BundleURLs: []v1alpha.BundleSource{
						{
							Name: "authz-bundle",
							URL:  allowedBundleURLPrefixes + "/bundle:latest",
						},
					},
				},
			},
		}

		err := k8sClient.Create(ctx, securityConfig)

		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("OPA is not enabled on this cluster and 'spec.opa' can therefore not be set"))
	})

	It("rejects a SecurityConfig with verification when the registry is unreachable", func() {
		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "securityconfig-verification-unreachable-"},
		}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, ns) })

		sc := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "security-config", Namespace: ns.Name},
			Spec: v1alpha.SecurityConfigSpec{
				ApplicationRef: "myapp",
				Opa: &v1alpha.OpenPolicyAgentSpec{
					Enabled: true,
					BundleURLs: []v1alpha.BundleSource{{
						Name: "authz-bundle",
						URL:  allowedBundleURLPrefixes + "/bundle:latest",
						Verification: &v1alpha.BundleSourceVerification{
							Source: v1alpha.GitHubRepositorySource{
								Repository: "kartverket/accesserator",
							},
						},
					}},
				},
			},
		}

		err := k8sClient.Create(ctx, sc)
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(Equal(
			fmt.Sprintf(
				"admission webhook \"vsecurityconfig-v1alpha.kb.io\" denied the request: "+
					"failed to resolve digest for %s", sc.Spec.Opa.BundleURLs[0].URL,
			),
		))
	})

	It("accepts a SecurityConfig when no bundle has verification set", func() {
		ns := &corev1.Namespace{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "securityconfig-no-verification-"},
		}
		Expect(k8sClient.Create(ctx, ns)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, ns) })

		sc := &v1alpha.SecurityConfig{
			ObjectMeta: metav1.ObjectMeta{Name: "security-config", Namespace: ns.Name},
			Spec: v1alpha.SecurityConfigSpec{
				ApplicationRef: "myapp",
				Opa: &v1alpha.OpenPolicyAgentSpec{
					Enabled: true,
					BundleURLs: []v1alpha.BundleSource{{
						Name: "authz-bundle",
						URL:  allowedBundleURLPrefixes + "/bundle:latest",
						// Verification intentionally omitted
					}},
				},
			},
		}

		Expect(k8sClient.Create(ctx, sc)).To(Succeed())
	})
})

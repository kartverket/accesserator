package maskinportenclient_test

import (
	"github.com/kartverket/accesserator/internal/state"
	"github.com/kartverket/accesserator/pkg/resourcegenerators/maskinporten/maskinportenclient"
	"github.com/kartverket/accesserator/pkg/utilities"
	naisiov1 "github.com/nais/liberator/pkg/apis/nais.io/v1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

var _ = Describe("MaskinportenClient GetDesired", func() {
	objectMeta := metav1.ObjectMeta{Name: "security-config-maskinporten", Namespace: "team-a"}

	config := func(spec naisiov1.MaskinportenClientSpec) state.MaskinportenConfig {
		return state.MaskinportenConfig{Enabled: true, Type: state.InlineClient, ClientSpec: &spec}
	}

	It("sets accessTokenLifetime to the CRD default when it is not set", func() {
		cfg := config(naisiov1.MaskinportenClientSpec{SecretName: "secret"})

		desired := maskinportenclient.GetDesired(objectMeta, cfg)

		Expect(desired.Spec.AccessTokenLifetime).To(HaveValue(Equal(3600)))
		Expect(cfg.ClientSpec.AccessTokenLifetime).To(BeNil(), "the resolved spec must not be modified")
	})

	It("keeps an accessTokenLifetime that is set", func() {
		desired := maskinportenclient.GetDesired(
			objectMeta,
			config(naisiov1.MaskinportenClientSpec{AccessTokenLifetime: utilities.Ptr(120)}),
		)

		Expect(desired.Spec.AccessTokenLifetime).To(HaveValue(Equal(120)))
	})
})

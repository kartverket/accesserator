package maskinportenclient

import (
	"github.com/kartverket/accesserator/internal/state"
	"github.com/kartverket/accesserator/pkg/utilities"
	naisiov1 "github.com/nais/liberator/pkg/apis/nais.io/v1"
	v1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// defaultAccessTokenLifetime is the default of accessTokenLifetime in the MaskinportenClient CRD. Setting it in the
// desired spec keeps it equal to the stored object, which the API server defaults, so it is not updated on every
// reconcile.
const defaultAccessTokenLifetime = 3600

func GetDesired(objectMeta v1.ObjectMeta, maskinportenConfig state.MaskinportenConfig) *naisiov1.MaskinportenClient {
	if !maskinportenConfig.Enabled ||
		(maskinportenConfig.Type != state.InlineClient && maskinportenConfig.Type != state.None) {
		return nil
	}

	spec := *maskinportenConfig.ClientSpec
	if spec.AccessTokenLifetime == nil {
		spec.AccessTokenLifetime = utilities.Ptr(defaultAccessTokenLifetime)
	}

	return &naisiov1.MaskinportenClient{
		ObjectMeta: objectMeta,
		Spec:       spec,
	}
}

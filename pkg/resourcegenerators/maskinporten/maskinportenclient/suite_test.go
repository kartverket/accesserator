package maskinportenclient_test

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestMaskinportenClient(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "MaskinportenClient Suite")
}

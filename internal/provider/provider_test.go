package provider

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov5"
	"github.com/hashicorp/terraform-plugin-mux/tf5muxserver"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr/v2/scalr/client"
	"github.com/scalr/go-scalr/v2/scalr/schemas"
	"github.com/scalr/go-scalr/v2/scalr/value"
)

const testProviderVersion = "test"

var testAccProvider provider.Provider

func init() {
	schema.DescriptionKind = schema.StringMarkdown
	testAccProvider = New(testProviderVersion)()
}

func protoV5ProviderFactories(t *testing.T) map[string]func() (tfprotov5.ProviderServer, error) {
	ctx := context.Background()

	providers := []func() tfprotov5.ProviderServer{
		providerserver.NewProtocol5(testAccProvider),
		testAccProviderSDK.GRPCProvider,
	}

	muxServer, err := tf5muxserver.NewMuxServer(ctx, providers...)
	if err != nil {
		t.Fatal(err.Error())
	}

	return map[string]func() (tfprotov5.ProviderServer, error){
		"scalr": func() (tfprotov5.ProviderServer, error) { return muxServer.ProviderServer(), nil },
	}
}

// testAccStoreAttr stores an attribute of a resource for a later step.
func testAccStoreAttr(resId, attr string, value *string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resId]
		if !ok {
			return fmt.Errorf("Not found: %s", resId)
		}
		*value = rs.Primary.Attributes[attr]
		return nil
	}
}

// testAccAgentPoolMTLSUnavailable probes once whether the account can enable mTLS enforcement.
// It returns the reason when it cannot. The account quota is not in the public API, so the probe
// enables enforcement on a new agent pool: with no agents, a 422 means that the account lacks the
// quota or that Scalr has no mTLS endpoint.
var testAccAgentPoolMTLSUnavailable = sync.OnceValues(func() (string, error) {
	scalrClient := createScalrClientV2()
	pool, err := scalrClient.AgentPool.CreateAgentPool(ctx, &schemas.AgentPoolRequest{
		Attributes: schemas.AgentPoolAttributesRequest{
			Name: value.Set(acctest.RandomWithPrefix("test-mtls-probe")),
		},
	}, nil)
	if err != nil {
		return "", fmt.Errorf("creating the probe agent pool: %w", err)
	}
	defer func() { _ = scalrClient.AgentPool.DeleteAgentPool(ctx, pool.ID) }()

	err = scalrClient.AgentPoolMTLSCertificate.EnableMtlsEnforcement(ctx, pool.ID)
	if errors.Is(err, client.ErrUnprocessableEntity) {
		return err.Error(), nil
	}
	return "", err
})

// testAccPreCheckAgentPoolMTLS skips the test when the account cannot enable mTLS enforcement.
func testAccPreCheckAgentPoolMTLS(t *testing.T) {
	testAccPreCheck(t)
	reason, err := testAccAgentPoolMTLSUnavailable()
	if err != nil {
		t.Fatal(err)
	}
	if reason != "" {
		t.Skipf("mTLS enforcement is not available in the test account: %s", reason)
	}
}

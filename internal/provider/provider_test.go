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

// The public API does not expose the mTLS quota, so probe a new pool once per test run.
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
	err = scalrClient.AgentPoolMTLSCertificate.EnableMtlsEnforcement(ctx, pool.ID)
	if cleanupErr := scalrClient.AgentPool.DeleteAgentPool(ctx, pool.ID); cleanupErr != nil {
		return "", errors.Join(err, fmt.Errorf("deleting the probe agent pool %s: %w", pool.ID, cleanupErr))
	}
	return agentPoolMTLSProbeResult(err)
})

func agentPoolMTLSProbeResult(err error) (string, error) {
	var apiErr *client.JSONAPIError
	if errors.Is(err, client.ErrUnprocessableEntity) && errors.As(err, &apiErr) {
		switch apiErr.Detail {
		case "mTLS enforcement is not available for your account.", "The Scalr platform has no mTLS endpoint configured.":
			return apiErr.Detail, nil
		}
	}
	return "", err
}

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

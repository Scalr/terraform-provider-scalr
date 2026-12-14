package provider

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr/v2/scalr/client"
)

func TestAgentPoolMTLSProbeResult(t *testing.T) {
	for _, tt := range []struct {
		detail string
		skip   bool
	}{
		{"mTLS enforcement is not available for your account.", true},
		{"The Scalr platform has no mTLS endpoint configured.", true},
		{"Invalid agent pool.", false},
	} {
		t.Run(tt.detail, func(t *testing.T) {
			err := &client.UnprocessableEntityError{Err: &client.JSONAPIError{Detail: tt.detail}}
			reason, got := agentPoolMTLSProbeResult(err)
			if tt.skip {
				if got != nil || reason != tt.detail {
					t.Errorf("expected skip reason, got %q, %v", reason, got)
				}
			} else if !errors.Is(got, err) || reason != "" {
				t.Errorf("expected probe error, got %q, %v", reason, got)
			}
		})
	}
}

func TestAccScalrAgentPoolMTLSEnforcementResource_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")
	var poolID string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckAgentPoolMTLS(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrAgentPoolMTLSEnforcementDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccScalrAgentPoolMTLSEnforcementConfig(name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrPair(
						"scalr_agent_pool_mtls_enforcement.test", "id", "scalr_agent_pool.test", "id",
					),
					testAccCheckScalrAgentPoolMTLSEnforcement("scalr_agent_pool.test", true),
					testAccStoreAttr("scalr_agent_pool.test", "id", &poolID),
				),
			},
			{
				// A second resource for the pool fails instead of sharing it.
				Config: testAccScalrAgentPoolMTLSEnforcementConfig(name) + `

resource "scalr_agent_pool_mtls_enforcement" "duplicate" {
  agent_pool_id = scalr_agent_pool_mtls_enforcement.test.agent_pool_id
}`,
				ExpectError: regexp.MustCompile("already has mTLS enforcement"),
			},
			{
				ResourceName:      "scalr_agent_pool_mtls_enforcement.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Enforcement turned off outside Terraform is turned on again.
				PreConfig: func() { testAccDisableAgentPoolMTLSEnforcement(t, poolID) },
				Config:    testAccScalrAgentPoolMTLSEnforcementConfig(name),
				Check:     testAccCheckScalrAgentPoolMTLSEnforcement("scalr_agent_pool.test", true),
			},
			{
				// Removing the resource while the pool stays turns enforcement off.
				Config: testAccScalrAgentPoolMTLSEnforcementPoolConfig(name),
				Check:  testAccCheckScalrAgentPoolMTLSEnforcement("scalr_agent_pool.test", false),
			},
		},
	})
}

// testAccDisableAgentPoolMTLSEnforcement turns enforcement off outside Terraform.
func testAccDisableAgentPoolMTLSEnforcement(t *testing.T, agentPoolID string) {
	t.Helper()
	if err := createScalrClientV2().AgentPoolMTLSCertificate.DisableMtlsEnforcement(ctx, agentPoolID); err != nil {
		t.Fatal(err)
	}
}

func testAccCheckScalrAgentPoolMTLSEnforcement(resId string, want bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resId]
		if !ok {
			return fmt.Errorf("Not found: %s", resId)
		}

		pool, err := createScalrClientV2().AgentPool.GetAgentPool(ctx, rs.Primary.ID, nil)
		if err != nil {
			return err
		}
		if pool.Attributes.MtlsEnforcement != want {
			return fmt.Errorf("agent pool %s has mtls-enforcement %t, want %t", pool.ID, pool.Attributes.MtlsEnforcement, want)
		}
		return nil
	}
}

func testAccCheckScalrAgentPoolMTLSEnforcementDestroy(s *terraform.State) error {
	scalrClient := createScalrClientV2()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "scalr_agent_pool_mtls_enforcement" {
			continue
		}

		pool, err := scalrClient.AgentPool.GetAgentPool(ctx, rs.Primary.ID, nil)
		if err != nil {
			if errors.Is(err, client.ErrNotFound) {
				continue
			}
			return err
		}
		if pool.Attributes.MtlsEnforcement {
			return fmt.Errorf("agent pool %s still has mTLS enforcement", pool.ID)
		}
	}

	return nil
}

func testAccScalrAgentPoolMTLSEnforcementConfig(name string) string {
	return fmt.Sprintf(`
resource "scalr_agent_pool" "test" {
  name       = %q
  account_id = %q
}

resource "scalr_agent_pool_mtls_enforcement" "test" {
  agent_pool_id = scalr_agent_pool.test.id
}`, name, defaultAccount)
}

func testAccScalrAgentPoolMTLSEnforcementPoolConfig(name string) string {
	return fmt.Sprintf(`
resource "scalr_agent_pool" "test" {
  name       = %q
  account_id = %q
}`, name, defaultAccount)
}

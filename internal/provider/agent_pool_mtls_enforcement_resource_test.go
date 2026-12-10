package provider

import (
	"errors"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr/v2/scalr/client"
)

func TestAccScalrAgentPoolMTLSEnforcementResource_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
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
				),
			},
			{
				ResourceName:      "scalr_agent_pool_mtls_enforcement.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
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

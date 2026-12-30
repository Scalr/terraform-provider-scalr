package provider

import (
	"fmt"
	"log"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/scalr/go-scalr"
)

func TestAccPolicyGroupDataSource_basic(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupConfig(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "id"),
				),
			},
			{
				Config:      `data scalr_policy_group test {}`,
				ExpectError: regexp.MustCompile(`At least one of these attributes must be configured: \[id,name]`),
				PlanOnly:    true,
			},
			{
				Config:      `data scalr_policy_group test {id = ""}`,
				ExpectError: regexp.MustCompile("Attribute id must not be empty"),
				PlanOnly:    true,
			},
			{
				Config:      `data scalr_policy_group test {name = ""}`,
				ExpectError: regexp.MustCompile("Attribute name must not be empty"),
				PlanOnly:    true,
			},
			{
				PreConfig: waitForPolicyGroupFetch(fmt.Sprintf("test-pg-%d", rInt)),
				Config:    testAccPolicyGroupDataSourceConfig(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "id"),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"name",
						fmt.Sprintf("test-pg-%d", rInt),
					),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"status",
						string(scalr.PolicyGroupStatusActive),
					),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"evaluate_on",
						policyGroupEvaluateOnPostPlan,
					),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckNoResourceAttr("data.scalr_policy_group.test", "vcs_repo.0.tag"),
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("data.scalr_policy_group.test", "environments.#"),
				),
			},
			{
				Config: fmt.Sprintf(`
					data "scalr_policy_group" "test" {
					  name       = "not-exists"
					  account_id = "%s"
					}
				`, defaultAccount),
				ExpectError: regexp.MustCompile(fmt.Sprintf(
					`Policy\s+group\s+with\s+ID\s+'',\s+name\s+'%s'\s+and\s+account_id\s+'%s'\s+not\s+found`,
					"not-exists", defaultAccount,
				)),
				PlanOnly: true,
			},
		},
	})
}

func TestAccPolicyGroupDataSource_vcsRepoTag(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupTagConfig(rInt, policyGroupRepoTag),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "id"),
				),
			},
			{
				PreConfig: waitForPolicyGroupFetch(fmt.Sprintf("test-pg-%d", rInt)),
				Config:    testAccPolicyGroupTagDataSourceConfig(rInt, policyGroupRepoTag),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"status",
						string(scalr.PolicyGroupStatusActive),
					),
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test",
						"vcs_repo.0.tag",
						policyGroupRepoTag,
					),
					// A pinned group tracks no branch, so the data source reports none.
					resource.TestCheckNoResourceAttr("data.scalr_policy_group.test", "vcs_repo.0.branch"),
				),
			},
		},
	})
}

func TestAccPolicyGroupDataSource_conditions(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupConditionsConfig(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "id"),
				),
			},
			{
				PreConfig: waitForPolicyGroupFetch(fmt.Sprintf("test-pg-%d", rInt)),
				Config:    testAccPolicyGroupConditionsDataSourceConfig(rInt),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"data.scalr_policy_group.test", "conditions.0.strategy", "all",
					),
					resource.TestCheckTypeSetElemAttr(
						"data.scalr_policy_group.test",
						"conditions.0.environment_types.*",
						"production",
					),
					resource.TestCheckResourceAttrPair(
						"data.scalr_policy_group.test", "conditions.0.tag_ids.0",
						"scalr_tag.test", "id",
					),
				),
			},
		},
	})
}

func waitForPolicyGroupFetch(name string) func() {
	return func() {
		scalrClient := testAccProviderSDK.Meta().(*scalr.Client)

		pgl, err := scalrClient.PolicyGroups.List(ctx, scalr.PolicyGroupListOptions{
			Account: defaultAccount,
			Name:    name,
		})
		if err != nil || len(pgl.Items) == 0 {
			log.Fatalf("The test policy group on account %s was not created: %v", defaultAccount, err)
		}

		pgID := pgl.Items[0].ID

		for i := 0; i < 60; i++ {
			pg, err := scalrClient.PolicyGroups.Read(ctx, pgID)
			if err != nil {
				log.Fatalf("Error polling policy group %s: %v", pgID, err)
			}
			if pg.Status != scalr.PolicyGroupStatusFetching {
				if pg.Status != scalr.PolicyGroupStatusActive {
					log.Fatalf("Invalid policy group status: '%s'", pg.Status)
				}
				return
			}
			time.Sleep(time.Second)
		}
		log.Fatal("Policy group has not become active after 60 seconds")
	}
}

func testAccPolicyGroupConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_policy_group" "test" {
  name            = "test-pg-%[1]d"
  account_id      = "%[4]s"
  vcs_provider_id = scalr_vcs_provider.test.id
  vcs_repo {
	identifier = "%s"
    path       = "%s"
  }
}
`, rInt, string(scalr.Github), githubToken, defaultAccount, policyGroupVcsRepoID, policyGroupVcsRepoPath)
}

func testAccPolicyGroupDataSourceConfig(rInt int) string {
	return fmt.Sprintf(`
%s

data "scalr_policy_group" "test" {
  id         = scalr_policy_group.test.id
  name       = scalr_policy_group.test.name
  account_id = "%s"
}
`, testAccPolicyGroupConfig(rInt), defaultAccount)
}

func testAccPolicyGroupConditionsDataSourceConfig(rInt int) string {
	return fmt.Sprintf(`
%s

data "scalr_policy_group" "test" {
  id         = scalr_policy_group.test.id
  name       = scalr_policy_group.test.name
  account_id = "%s"
}
`, testAccPolicyGroupConditionsConfig(rInt), defaultAccount)
}

func testAccPolicyGroupTagDataSourceConfig(rInt int, tag string) string {
	return fmt.Sprintf(`
%s

data "scalr_policy_group" "test" {
  id         = scalr_policy_group.test.id
  name       = scalr_policy_group.test.name
  account_id = "%s"
}
`, testAccPolicyGroupTagConfig(rInt, tag), defaultAccount)
}

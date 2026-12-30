package provider

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr"
	"github.com/scalr/go-scalr/v2/scalr/schemas"
	"github.com/scalr/go-scalr/v2/scalr/value"
)

const (
	policyGroupVcsRepoID   = "Scalr/tf-revizor-fixtures"
	policyGroupVcsRepoPath = "policies/clouds"
	commonFunctionsFolder  = "policies/instances"
	// Both tags must exist in policyGroupVcsRepoID.
	policyGroupRepoTag        = "1.0.0"
	policyGroupRepoTagUpdated = "1.1.0"
	policyGroupRepoBranch     = "master"
)

func TestAccPolicyGroup_basic(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupBasicConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"name",
						fmt.Sprintf("test-pg-%d", rInt),
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "status"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "evaluate_on", "post-plan"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "environments.#"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"common_functions_folder",
						commonFunctionsFolder,
					),
				),
			},
		},
	})
}

func TestAccPolicyGroup_update(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupBasicConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"name",
						fmt.Sprintf("test-pg-%d", rInt),
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "status"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "evaluate_on", "post-plan"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "environments.#"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"common_functions_folder",
						commonFunctionsFolder,
					),
				),
			},
			{
				Config: testAccPolicyGroupUpdateConfig(rInt),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("scalr_policy_group.test", plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"name",
						"updated_name",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "status"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "evaluate_on", "pre-plan"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "environments.#"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "common_functions_folder", ""),
				),
			},
		},
	})
}

func TestAccPolicyGroup_renamed(t *testing.T) {
	rInt := GetRandomInteger()
	policyGroup := &schemas.PolicyGroup{}

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupBasicConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", policyGroup),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"name",
						fmt.Sprintf("test-pg-%d", rInt),
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "status"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "evaluate_on", "post-plan"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "environments.#"),
				),
			},
			{
				// Rename the policy group outside of Terraform and refresh the state.
				// The plan still has a diff, because the config keeps the old name.
				PreConfig:          testAccCheckPolicyGroupRename(policyGroup),
				RefreshState:       true,
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"name",
						"renamed-outside-of-terraform",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "status"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"error_message",
						"",
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "opa_version"),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "evaluate_on", "post-plan"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"account_id",
						defaultAccount,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_provider_id"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.identifier",
						policyGroupVcsRepoID,
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.path",
						policyGroupVcsRepoPath,
					),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "vcs_repo.0.branch"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "policies.#"),
					resource.TestCheckResourceAttrSet("scalr_policy_group.test", "environments.#"),
				),
			},
			{
				// The config matching the new name produces no changes.
				Config:   testAccPolicyGroupRenamedConfig(rInt),
				PlanOnly: true,
			},
		},
	})
}

func TestAccPolicyGroup_vcsRepoTagConflictsWithBranch(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-conflict"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
    branch     = "dev"
    tag        = "v1.0.0"
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_vcsRepoTagEmpty(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-empty-tag"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
    tag        = ""
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_vcsRepoTag(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				// Start on a branch, so the next step pins a group whose plan already carries
				// a branch: the API rejects a request that sends a branch and a tag together.
				Config: testAccPolicyGroupBranchConfig(rInt, policyGroupRepoBranch),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckNoResourceAttr("scalr_policy_group.test", "vcs_repo.0.tag"),
				),
			},
			{
				Config: testAccPolicyGroupTagConfig(rInt, policyGroupRepoTag),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.tag",
						policyGroupRepoTag,
					),
					// A pinned group tracks no branch: pushes must not move the policies.
					resource.TestCheckNoResourceAttr("scalr_policy_group.test", "vcs_repo.0.branch"),
				),
			},
			{
				Config: testAccPolicyGroupTagConfig(rInt, policyGroupRepoTagUpdated),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.tag",
						policyGroupRepoTagUpdated,
					),
				),
			},
			{
				Config: testAccPolicyGroupBranchConfig(rInt, policyGroupRepoBranch),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckNoResourceAttr("scalr_policy_group.test", "vcs_repo.0.tag"),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test",
						"vcs_repo.0.branch",
						policyGroupRepoBranch,
					),
				),
			},
		},
	})
}

func TestAccPolicyGroup_conditions(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupConditionsConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.strategy", "all",
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.environment_types.#", "1",
					),
					resource.TestCheckTypeSetElemAttr(
						"scalr_policy_group.test", "conditions.0.environment_types.*", "production",
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.tag_ids.#", "1",
					),
					resource.TestCheckResourceAttrPair(
						"scalr_policy_group.test", "conditions.0.tag_ids.0",
						"scalr_tag.test", "id",
					),
				),
			},
			{
				Config: testAccPolicyGroupConditionsUpdateConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.strategy", "one-of",
					),
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.environment_types.#", "2",
					),
					resource.TestCheckTypeSetElemAttr(
						"scalr_policy_group.test", "conditions.0.environment_types.*", "staging",
					),
					// The tag condition is dropped, so no workspace tag is required.
					resource.TestCheckResourceAttr(
						"scalr_policy_group.test", "conditions.0.tag_ids.#", "0",
					),
				),
			},
			{
				// Removing the block evaluates the policy group in every workspace again.
				Config: testAccPolicyGroupConditionsRemovedConfig(rInt),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckPolicyGroupExists("scalr_policy_group.test", &schemas.PolicyGroup{}),
					resource.TestCheckResourceAttr("scalr_policy_group.test", "conditions.#", "0"),
				),
			},
		},
	})
}

func TestAccPolicyGroup_conditionsEmpty(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-empty-conditions"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
  }
  conditions {}
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Combination`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_conditionsInvalidEnvironmentType(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-invalid-environment-type"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
  }
  conditions {
    environment_types = ["prod"]
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Match`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_conditionsEmptyValues(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-empty-condition-values"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
  }
  conditions {
    tag_ids = []
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_conditionsInvalidStrategy(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		Steps: []resource.TestStep{
			{
				Config: `
resource "scalr_policy_group" "test" {
  name            = "test-pg-invalid-strategy"
  vcs_provider_id = "vcs-xxxxxxxxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
  }
  conditions {
    strategy          = "any"
    environment_types = ["production"]
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Attribute Value Match`),
				PlanOnly:    true,
			},
		},
	})
}

func TestAccPolicyGroup_import(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			// TODO: delete skip after SCALRCORE-19891
			t.Skip("Works with personal token but does not work with github action token.")
			testVcsAccGithubTokenPreCheck(t)
		},
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckPolicyGroupDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccPolicyGroupBasicConfig(rInt),
			},
			{
				ResourceName:      "scalr_policy_group.test",
				ImportState:       true,
				ImportStateVerify: true,
				// The policy group is still being fetched from VCS right after creation,
				// so its status and policies differ by the time it is imported.
				ImportStateVerifyIgnore: []string{"status", "policies"},
			},
		},
	})
}

func TestAccPolicyGroup_UpgradeFromSDK(t *testing.T) {
	rInt := GetRandomInteger()

	resource.Test(
		t, resource.TestCase{
			PreCheck: func() {
				// TODO: delete skip after SCALRCORE-19891
				t.Skip("Works with personal token but does not work with github action token.")
				testVcsAccGithubTokenPreCheck(t)
			},
			Steps: []resource.TestStep{
				{
					ExternalProviders: map[string]resource.ExternalProvider{
						"scalr": {
							Source:            "registry.scalr.io/scalr/scalr",
							VersionConstraint: "<=3.19.0",
						},
					},
					Config: testAccPolicyGroupBasicConfig(rInt),
					Check:  resource.TestCheckResourceAttrSet("scalr_policy_group.test", "id"),
				},
				{
					ProtoV5ProviderFactories: protoV5ProviderFactories(t),
					Config:                   testAccPolicyGroupBasicConfig(rInt),
					ConfigPlanChecks: resource.ConfigPlanChecks{
						PreApply: []plancheck.PlanCheck{
							plancheck.ExpectEmptyPlan(),
						},
					},
				},
			},
		},
	)
}

func testAccCheckPolicyGroupExists(resID string, policyGroup *schemas.PolicyGroup) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		scalrClient := createScalrClientV2()

		rs, ok := s.RootModule().Resources[resID]
		if !ok {
			return fmt.Errorf("not found: %s", resID)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no instance ID is set")
		}

		pg, err := scalrClient.PolicyGroup.GetPolicyGroup(ctx, rs.Primary.ID, nil)
		if err != nil {
			return err
		}

		*policyGroup = *pg
		return nil
	}
}

func testAccCheckPolicyGroupDestroy(s *terraform.State) error {
	scalrClient := createScalrClientV2()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "scalr_policy_group" {
			continue
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no instance ID is set")
		}

		_, err := scalrClient.PolicyGroup.GetPolicyGroup(ctx, rs.Primary.ID, nil)
		if err == nil {
			return fmt.Errorf("policy group %s still exists", rs.Primary.ID)
		}
	}

	return nil
}

func testAccCheckPolicyGroupRename(policyGroup *schemas.PolicyGroup) func() {
	return func() {
		scalrClient := createScalrClientV2()

		_, err := scalrClient.PolicyGroup.UpdatePolicyGroup(
			context.Background(),
			policyGroup.ID,
			&schemas.PolicyGroupRequest{
				Attributes: schemas.PolicyGroupAttributesRequest{
					Name: value.Set("renamed-outside-of-terraform"),
				},
			},
			nil,
		)
		if err != nil {
			log.Fatalf("Could not rename policy group outside of terraform: %v", err)
		}
	}
}

func testAccPolicyGroupBasicConfig(rInt int) string {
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
  common_functions_folder = "%s"
}
`,
		rInt,
		string(scalr.Github),
		githubToken,
		defaultAccount,
		policyGroupVcsRepoID,
		policyGroupVcsRepoPath,
		commonFunctionsFolder,
	)
}

func testAccPolicyGroupUpdateConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_policy_group" "test" {
  name            = "updated_name"
  account_id      = "%[4]s"
  vcs_provider_id = scalr_vcs_provider.test.id
  evaluate_on     = "pre-plan"
  vcs_repo {
	identifier = "%s"
    path       = "%s"
  }
}
`, rInt, string(scalr.Github), githubToken, defaultAccount, policyGroupVcsRepoID, policyGroupVcsRepoPath)
}

func testAccPolicyGroupRenamedConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_policy_group" "test" {
  name            = "renamed-outside-of-terraform"
  account_id      = "%[4]s"
  vcs_provider_id = scalr_vcs_provider.test.id
  vcs_repo {
	identifier = "%s"
    path       = "%s"
  }
  common_functions_folder = "%s"
}
`,
		rInt,
		string(scalr.Github),
		githubToken,
		defaultAccount,
		policyGroupVcsRepoID,
		policyGroupVcsRepoPath,
		commonFunctionsFolder,
	)
}

func testAccPolicyGroupConditionsConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_tag" "test" {
  name       = "test-pg-tag-%[1]d"
  account_id = "%[4]s"
}

resource "scalr_policy_group" "test" {
  name            = "test-pg-%[1]d"
  account_id      = "%[4]s"
  vcs_provider_id = scalr_vcs_provider.test.id
  vcs_repo {
    identifier = "%s"
    path       = "%s"
  }
  conditions {
    environment_types = ["production"]
    tag_ids           = [scalr_tag.test.id]
  }
}
`, rInt, string(scalr.Github), githubToken, defaultAccount, policyGroupVcsRepoID, policyGroupVcsRepoPath)
}

func testAccPolicyGroupConditionsUpdateConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_tag" "test" {
  name       = "test-pg-tag-%[1]d"
  account_id = "%[4]s"
}

resource "scalr_policy_group" "test" {
  name            = "test-pg-%[1]d"
  account_id      = "%[4]s"
  vcs_provider_id = scalr_vcs_provider.test.id
  vcs_repo {
    identifier = "%s"
    path       = "%s"
  }
  conditions {
    strategy          = "one-of"
    environment_types = ["production", "staging"]
  }
}
`, rInt, string(scalr.Github), githubToken, defaultAccount, policyGroupVcsRepoID, policyGroupVcsRepoPath)
}

func testAccPolicyGroupConditionsRemovedConfig(rInt int) string {
	return fmt.Sprintf(`
resource "scalr_vcs_provider" "test" {
  name     = "test-github-%d"
  vcs_type = "%s"
  token    = "%s"
}

resource "scalr_tag" "test" {
  name       = "test-pg-tag-%[1]d"
  account_id = "%[4]s"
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

func testAccPolicyGroupTagConfig(rInt int, tag string) string {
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
    tag        = "%s"
  }
}
`,
		rInt,
		string(scalr.Github),
		githubToken,
		defaultAccount,
		policyGroupVcsRepoID,
		policyGroupVcsRepoPath,
		tag,
	)
}

func testAccPolicyGroupBranchConfig(rInt int, branch string) string {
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
    branch     = "%s"
  }
}
`,
		rInt,
		string(scalr.Github),
		githubToken,
		defaultAccount,
		policyGroupVcsRepoID,
		policyGroupVcsRepoPath,
		branch,
	)
}

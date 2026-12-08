package provider

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	scalrV2 "github.com/scalr/go-scalr/v2/scalr"
	clientV2 "github.com/scalr/go-scalr/v2/scalr/client"
)

func TestAccScalrModuleNamespaceEnvironment_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-namespace")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrModuleNamespaceEnvironmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccScalrModuleNamespaceEnvironmentBasic(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckScalrModuleNamespaceEnvironmentExists("scalr_module_namespace_environment.test"),
					resource.TestCheckResourceAttrPair(
						"scalr_module_namespace_environment.test", "module_namespace_id",
						"scalr_module_namespace.test", "id",
					),
					resource.TestCheckResourceAttrPair(
						"scalr_module_namespace_environment.test", "environment_id",
						"scalr_environment.test", "id",
					),
				),
			},
			{
				Config: testAccScalrModuleNamespaceEnvironmentBasic(name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectEmptyPlan(),
					},
				},
			},
		},
	})
}

func TestAccScalrModuleNamespaceEnvironment_import(t *testing.T) {
	name := acctest.RandomWithPrefix("test-namespace")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrModuleNamespaceEnvironmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccScalrModuleNamespaceEnvironmentBasic(name),
			},
			{
				ResourceName:      "scalr_module_namespace_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// Each link is independent: removing one leaves the other in place, and neither
// is affected by the environments attribute of the namespace, which is omitted here.
func TestAccScalrModuleNamespaceEnvironment_independentLinks(t *testing.T) {
	name := acctest.RandomWithPrefix("test-namespace")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrModuleNamespaceEnvironmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccScalrModuleNamespaceEnvironmentTwoLinks(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckScalrModuleNamespaceEnvironmentExists("scalr_module_namespace_environment.first"),
					testAccCheckScalrModuleNamespaceEnvironmentExists("scalr_module_namespace_environment.second"),
				),
			},
			{
				Config: testAccScalrModuleNamespaceEnvironmentOneLink(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckScalrModuleNamespaceEnvironmentExists("scalr_module_namespace_environment.first"),
				),
			},
		},
	})
}

func TestAccScalrModuleNamespaceEnvironment_sharedNamespace(t *testing.T) {
	name := acctest.RandomWithPrefix("test-namespace")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrModuleNamespaceEnvironmentDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccScalrModuleNamespaceEnvironmentShared(name),
				ExpectError: regexp.MustCompile("shared module namespace"),
			},
		},
	})
}

func TestAccScalrModuleNamespaceEnvironment_invalidImportID(t *testing.T) {
	name := acctest.RandomWithPrefix("test-namespace")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrModuleNamespaceEnvironmentDestroy,
		Steps: []resource.TestStep{
			{
				Config: testAccScalrModuleNamespaceEnvironmentBasic(name),
			},
			{
				ResourceName:  "scalr_module_namespace_environment.test",
				ImportState:   true,
				ImportStateId: "modns-xxxxxxxxxx",
				ExpectError:   regexp.MustCompile("Expected import ID in the format"),
			},
		},
	})
}

func testAccScalrModuleNamespaceEnvironmentBasic(name string) string {
	return fmt.Sprintf(`
resource "scalr_environment" "test" {
  name       = "%[1]s-env"
  account_id = "%[2]s"
}

resource "scalr_module_namespace" "test" {
  name = "%[1]s"
}

resource "scalr_module_namespace_environment" "test" {
  module_namespace_id = scalr_module_namespace.test.id
  environment_id      = scalr_environment.test.id
}`, name, defaultAccount)
}

func testAccScalrModuleNamespaceEnvironmentTwoLinks(name string) string {
	return fmt.Sprintf(`
resource "scalr_environment" "first" {
  name       = "%[1]s-env-1"
  account_id = "%[2]s"
}

resource "scalr_environment" "second" {
  name       = "%[1]s-env-2"
  account_id = "%[2]s"
}

resource "scalr_module_namespace" "test" {
  name = "%[1]s"
}

resource "scalr_module_namespace_environment" "first" {
  module_namespace_id = scalr_module_namespace.test.id
  environment_id      = scalr_environment.first.id
}

resource "scalr_module_namespace_environment" "second" {
  module_namespace_id = scalr_module_namespace.test.id
  environment_id      = scalr_environment.second.id
}`, name, defaultAccount)
}

func testAccScalrModuleNamespaceEnvironmentOneLink(name string) string {
	return fmt.Sprintf(`
resource "scalr_environment" "first" {
  name       = "%[1]s-env-1"
  account_id = "%[2]s"
}

resource "scalr_environment" "second" {
  name       = "%[1]s-env-2"
  account_id = "%[2]s"
}

resource "scalr_module_namespace" "test" {
  name = "%[1]s"
}

resource "scalr_module_namespace_environment" "first" {
  module_namespace_id = scalr_module_namespace.test.id
  environment_id      = scalr_environment.first.id
}`, name, defaultAccount)
}

func testAccScalrModuleNamespaceEnvironmentShared(name string) string {
	return fmt.Sprintf(`
resource "scalr_environment" "test" {
  name       = "%[1]s-env"
  account_id = "%[2]s"
}

resource "scalr_module_namespace" "test" {
  name      = "%[1]s"
  is_shared = true
}

resource "scalr_module_namespace_environment" "test" {
  module_namespace_id = scalr_module_namespace.test.id
  environment_id      = scalr_environment.test.id
}`, name, defaultAccount)
}

func testAccCheckScalrModuleNamespaceEnvironmentExists(resId string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		scalrClient := createScalrClientV2()

		rs, ok := s.RootModule().Resources[resId]
		if !ok {
			return fmt.Errorf("Not found: %s", resId)
		}

		namespaceID := rs.Primary.Attributes["module_namespace_id"]
		environmentID := rs.Primary.Attributes["environment_id"]

		namespace, err := scalrClient.ModuleNamespace.GetModuleNamespace(ctx, namespaceID)
		if err != nil {
			return err
		}

		for _, env := range namespace.Relationships.Environments {
			if env != nil && env.ID == environmentID {
				return nil
			}
		}

		return fmt.Errorf("Environment %s is not linked to module namespace %s", environmentID, namespaceID)
	}
}

func testAccCheckScalrModuleNamespaceEnvironmentDestroy(s *terraform.State) error {
	scalrClient := createScalrClientV2()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "scalr_module_namespace_environment" {
			continue
		}

		namespaceID := rs.Primary.Attributes["module_namespace_id"]
		environmentID := rs.Primary.Attributes["environment_id"]

		namespace, err := scalrClient.ModuleNamespace.GetModuleNamespace(ctx, namespaceID)
		if err != nil {
			// The namespace is gone, so the link is gone with it.
			continue
		}

		for _, env := range namespace.Relationships.Environments {
			if env != nil && env.ID == environmentID {
				return fmt.Errorf(
					"Environment %s is still linked to module namespace %s",
					environmentID, namespaceID,
				)
			}
		}
	}

	return nil
}

// Destroying a module-driven workspace and the environment link in parallel lets the unlink
// reach the server first, and the server rejects it while the workspace still exists. The
// unlink must be retried instead of failing the destroy. See SCALRCORE-42022.
func TestModuleNamespaceEnvironmentUnlinkRetriesWhileInUse(t *testing.T) {
	const inUseBody = `{"errors":[{"status":"422","title":"Invalid Relationship","detail":` +
		`"Cannot remove some environment links from the module namespace because modules from ` +
		`this namespace are used in the following workspaces: ws-xxxxxxxxxx (environment: ` +
		`env-xxxxxxxxxx).","source":{"pointer":"/data/relationships/environments"}}]}`

	tests := []struct {
		name          string
		responses     []stubResponse
		wantAttempts  int
		wantErrSubstr string
	}{
		{
			name:         "succeeds once the workspace is gone",
			responses:    []stubResponse{{422, inUseBody}, {422, inUseBody}, {204, ""}},
			wantAttempts: 3,
		},
		{
			name:         "no retry when the first attempt succeeds",
			responses:    []stubResponse{{204, ""}},
			wantAttempts: 1,
		},
		{
			name: "another 422 is not retried",
			responses: []stubResponse{{422, `{"errors":[{"status":"422",` +
				`"title":"Invalid Relationship","detail":"Environments can't be specified for a ` +
				`shared module namespace.","source":{"pointer":"/data/relationships/environments"}}]}`}},
			wantAttempts:  1,
			wantErrSubstr: "shared module namespace",
		},
		{
			name:         "a gone link is not an error",
			responses:    []stubResponse{{404, `{"errors":[{"status":"404","title":"Not Found"}]}`}},
			wantAttempts: 1,
		},
		{
			name:          "gives up after the timeout",
			responses:     []stubResponse{{422, inUseBody}},
			wantErrSubstr: "used in the following workspaces",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &stubTransport{responses: tt.responses}
			r := &moduleNamespaceEnvironmentResource{}
			r.ClientV2 = scalrV2.NewClient(
				"example.scalr.io", "not-a-token",
				clientV2.WithHTTPClient(&http.Client{Transport: stub}),
				clientV2.WithRetryMax(0),
			)

			err := r.unlinkEnvironment(
				t.Context(), "modns-xxxxxxxxxx", "env-xxxxxxxxxx",
				50*time.Millisecond, time.Millisecond,
			)

			if tt.wantErrSubstr == "" {
				if err != nil {
					t.Fatalf("expected no error, got: %s", err)
				}
			} else {
				if err == nil {
					t.Fatalf("expected an error containing %q, got none", tt.wantErrSubstr)
				}
				if !strings.Contains(err.Error(), tt.wantErrSubstr) {
					t.Fatalf("expected an error containing %q, got: %s", tt.wantErrSubstr, err)
				}
			}

			if tt.wantAttempts > 0 && stub.attempts != tt.wantAttempts {
				t.Fatalf("expected %d attempts, got %d", tt.wantAttempts, stub.attempts)
			}
			if tt.wantAttempts == 0 && stub.attempts < 2 {
				t.Fatalf("expected the unlink to be retried, got %d attempts", stub.attempts)
			}
		})
	}
}

type stubResponse struct {
	status int
	body   string
}

// stubTransport answers each request with the next canned response, repeating the last one.
type stubTransport struct {
	responses []stubResponse
	attempts  int
}

func (s *stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp := s.responses[min(s.attempts, len(s.responses)-1)]
	s.attempts++

	return &http.Response{
		StatusCode: resp.status,
		Status:     http.StatusText(resp.status),
		Header:     http.Header{"Content-Type": []string{"application/vnd.api+json"}},
		Body:       io.NopCloser(strings.NewReader(resp.body)),
		Request:    req,
	}, nil
}

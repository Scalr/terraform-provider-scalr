package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr/v2/scalr"
	"github.com/scalr/go-scalr/v2/scalr/client"
	"github.com/scalr/go-scalr/v2/scalr/ops/agent_pool_mtls_certificate"
	"github.com/scalr/go-scalr/v2/scalr/schemas"
)

func testAgentPoolCertificate(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "agent-pool"},
		NotBefore:    time.Now(),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestCertificateFingerprint(t *testing.T) {
	der := testAgentPoolCertificate(t)
	sum := sha256.Sum256(der)

	got, err := certificateFingerprint(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	if want := hex.EncodeToString(sum[:]); got != want {
		t.Errorf("certificateFingerprint() = %q, want %q", got, want)
	}

	if _, err := certificateFingerprint("not a certificate"); err == nil {
		t.Error("certificateFingerprint() returned no error for a value that is not PEM")
	}
	for _, block := range []*pem.Block{
		{Type: "CERTIFICATE REQUEST", Bytes: der},
		{Type: "CERTIFICATE", Bytes: []byte("invalid DER")},
	} {
		if _, err := certificateFingerprint(string(pem.EncodeToMemory(block))); err == nil {
			t.Errorf("accepted invalid %s", block.Type)
		}
	}
}

func TestAgentPoolMTLSCertificateValidation(t *testing.T) {
	var resp frameworkresource.SchemaResponse
	(&agentPoolMTLSCertificateResource{}).Schema(t.Context(), frameworkresource.SchemaRequest{}, &resp)
	csr := testAccAgentPoolCSR(t)
	block, _ := pem.Decode([]byte(csr))
	block.Bytes[len(block.Bytes)-1] ^= 1
	// LibreSSL can encode P-256 parameters explicitly instead of naming the curve.
	const explicitCurveCSR = `-----BEGIN CERTIFICATE REQUEST-----
MIIBvzCCAWUCAQAwDzENMAsGA1UEAwwEdGVzdDCCAUswggEDBgcqhkjOPQIBMIH3
AgEBMCwGByqGSM49AQECIQD/////AAAAAQAAAAAAAAAAAAAAAP//////////////
/zBbBCD/////AAAAAQAAAAAAAAAAAAAAAP///////////////AQgWsY12Ko6k+ez
671VdpiGvGUdBrDMU7D2O848PifSYEsDFQDEnTYIhucEk2pmeOETnSa3gZ9+kARB
BGsX0fLhLEJH+Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT+NC4v4af5uO5+tKfA+e
FivOM1drMV7Oy7ZAaDe/UfUCIQD/////AAAAAP//////////vOb6racXnoTzucrC
/GMlUQIBAQNCAATw9stxsC4gTbptcjSSt4MBP3AxCVNmrb3ZWwZhESnmYrHxOwGA
XB7YlJ9uqpV48CsqsY7ze5rqVMQeAkeiJFDToAAwCgYIKoZIzj0EAwIDSAAwRQIh
AMXTbVj2mcmlBBsXmbvrw84Bsg4k6Fn7za1kKFOTvyj7AiAPAas5eiJCGopdPRT9
ICqJAZlRsJ7A6gpnEVA8GhORdA==
-----END CERTIFICATE REQUEST-----
`

	for _, tt := range []struct {
		name, attribute string
		value           types.String
		wantError       bool
	}{
		{"valid CSR", "csr_pem", types.StringValue(csr), false},
		{"explicit EC parameters", "csr_pem", types.StringValue(explicitCurveCSR), false},
		{"unknown CSR", "csr_pem", types.StringUnknown(), false},
		{"invalid DER", "csr_pem", types.StringValue("-----BEGIN CERTIFICATE REQUEST-----\nYWJj\n-----END CERTIFICATE REQUEST-----"), true},
		{"malformed CSR", "csr_pem", types.StringValue("not PEM"), true},
		{"invalid signature", "csr_pem", types.StringValue(string(pem.EncodeToMemory(block))), true},
		{"default lifetime", "not_valid_after", types.StringNull(), false},
		{"unknown expiry", "not_valid_after", types.StringUnknown(), false},
		{"future expiry", "not_valid_after", types.StringValue("2099-12-01T02:00:00.5+02:00"), false},
		{"malformed expiry", "not_valid_after", types.StringValue("tomorrow"), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			attr := resp.Schema.Attributes[tt.attribute].(schema.StringAttribute)
			req := validator.StringRequest{Path: path.Root(tt.attribute), ConfigValue: tt.value}
			var result validator.StringResponse
			for _, v := range attr.Validators {
				v.ValidateString(t.Context(), req, &result)
			}
			if result.Diagnostics.HasError() != tt.wantError {
				t.Fatalf("want error %t, got %v", tt.wantError, result.Diagnostics)
			}
		})
	}
}

func TestAgentPoolMTLSCertificateExpiryPlan(t *testing.T) {
	ctx := t.Context()
	r := &agentPoolMTLSCertificateResource{}
	var schemaResp frameworkresource.SchemaResponse
	r.Schema(ctx, frameworkresource.SchemaRequest{}, &schemaResp)
	past := types.StringValue("2000-01-01T00:00:00Z")
	prior := tfsdk.State{Schema: schemaResp.Schema}
	if diags := prior.Set(ctx, &agentPoolMTLSCertificateResourceModel{
		AgentPoolID:         types.StringValue("apool-test"),
		CSRPEM:              types.StringValue("original CSR"),
		NotValidAfter:       past,
		ReplaceFingerprints: types.BoolValue(false),
	}); diags.HasError() {
		t.Fatal(diags)
	}

	for _, tt := range []struct {
		name, attribute string
		value           attr.Value
		wantError       bool
	}{
		{"unchanged past expiry", "not_valid_after", past, false},
		{"same past expiry with offset", "not_valid_after", types.StringValue("2000-01-01T02:00:00+02:00"), false},
		{"same past expiry with fraction", "not_valid_after", types.StringValue("2000-01-01T00:00:00.5Z"), false},
		{"update without signing", "replace_fingerprints", types.BoolValue(true), false},
		{"different pool", "agent_pool_id", types.StringValue("apool-other"), true},
		{"new CSR", "csr_pem", types.StringValue("new CSR"), true},
		{"default", "not_valid_after", types.StringNull(), false},
		{"unknown", "not_valid_after", types.StringUnknown(), false},
		{"future", "not_valid_after", types.StringValue("2099-01-01T02:00:00.5+02:00"), false},
		{"changed past expiry", "not_valid_after", types.StringValue("2001-01-01T00:00:00Z"), true},
		{"zero", "not_valid_after", types.StringValue("0001-01-01T00:00:00Z"), true},
		{"destroy after expiry", "", nil, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			state := prior
			plan := tfsdk.Plan(prior)
			if tt.value == nil {
				plan.Raw = tftypes.NewValue(plan.Raw.Type(), nil)
			} else if diags := plan.SetAttribute(ctx, path.Root(tt.attribute), tt.value); diags.HasError() {
				t.Fatal(diags)
			}
			cfg := tfsdk.Config(plan)
			var resp frameworkresource.ModifyPlanResponse
			r.ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{Config: cfg, State: state, Plan: plan}, &resp)
			if resp.Diagnostics.HasError() != tt.wantError {
				t.Errorf("want error %t, got %v", tt.wantError, resp.Diagnostics)
			}
			if tt.wantError {
				state.Raw = tftypes.NewValue(plan.Raw.Type(), nil)
				var refresh frameworkresource.ModifyPlanResponse
				r.ModifyPlan(ctx, frameworkresource.ModifyPlanRequest{Config: cfg, State: state, Plan: plan}, &refresh)
				if refresh.Diagnostics.HasError() {
					t.Fatalf("unexpected error after refresh removed the expired certificate: %v", refresh.Diagnostics)
				}
				var create frameworkresource.CreateResponse
				r.Create(ctx, frameworkresource.CreateRequest{Plan: plan}, &create)
				if !create.Diagnostics.HasError() {
					t.Error("expected create to reject the past expiry")
				}
			}
		})
	}
}

func TestAgentPoolMTLSCertificateExpiryReplacement(t *testing.T) {
	var schemaResp frameworkresource.SchemaResponse
	(&agentPoolMTLSCertificateResource{}).Schema(t.Context(), frameworkresource.SchemaRequest{}, &schemaResp)
	expiry := schemaResp.Schema.Attributes["not_valid_after"].(schema.StringAttribute)
	state := tfsdk.State{Schema: schemaResp.Schema}
	original := types.StringValue("2027-12-01T00:00:00Z")
	if diags := state.Set(t.Context(), &agentPoolMTLSCertificateResourceModel{NotValidAfter: original}); diags.HasError() {
		t.Fatal(diags)
	}

	for _, tt := range []struct {
		name, value string
		replace     bool
	}{
		{"offset", "2027-12-01T02:00:00+02:00", false},
		{"fractional seconds", "2027-12-01T00:00:00.5Z", false},
		{"next second", "2027-12-01T02:00:01+02:00", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := planmodifier.StringRequest{
				State: state, Plan: tfsdk.Plan(state), StateValue: original,
				ConfigValue: types.StringValue(tt.value), PlanValue: types.StringValue(tt.value),
			}
			resp := planmodifier.StringResponse{PlanValue: req.PlanValue}
			for _, modifier := range expiry.PlanModifiers {
				modifier.PlanModifyString(t.Context(), req, &resp)
			}
			if resp.Diagnostics.HasError() || resp.RequiresReplace != tt.replace {
				t.Fatalf("want replacement %t, got %t, diagnostics %v", tt.replace, resp.RequiresReplace, resp.Diagnostics)
			}
		})
	}
}

func TestNotValidAfterValue(t *testing.T) {
	apiTime := time.Date(2027, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name  string
		prior types.String
		want  string
	}{
		{"null", types.StringNull(), "2027-12-01T00:00:00Z"},
		{"unknown", types.StringUnknown(), "2027-12-01T00:00:00Z"},
		{"same UTC", types.StringValue("2027-12-01T00:00:00Z"), "2027-12-01T00:00:00Z"},
		{"same instant with offset", types.StringValue("2027-12-01T02:00:00+02:00"), "2027-12-01T02:00:00+02:00"},
		{"same second with fraction", types.StringValue("2027-12-01T00:00:00.5Z"), "2027-12-01T00:00:00.5Z"},
		{"other instant", types.StringValue("2027-12-01T00:00:00+02:00"), "2027-12-01T00:00:00Z"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := notValidAfterValue(tt.prior, apiTime).ValueString(); got != tt.want {
				t.Errorf("notValidAfterValue() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAgentPoolMTLSCertificateLookupFailure(t *testing.T) {
	der := testAgentPoolCertificate(t)
	certificate := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	fingerprint := fmt.Sprintf("%x", sha256.Sum256(der))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /agent-pools/apool-test/actions/sign-csr", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if _, ok := body["not-valid-after"]; ok {
			t.Error("unexpected expiry for default lifetime")
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"certificate": certificate})
	})
	lookups := 0
	mux.HandleFunc("GET /agent-pools/apool-test/mtls-certificates", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query") != fingerprint {
			t.Errorf("unexpected query: %s", r.URL.RawQuery)
		}
		lookups++
		if lookups == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `{"data":[{"id":"apcert-test","attributes":{"fingerprint":%q,"status":"active"}}]}`, fingerprint)
	})
	revoked := false
	mux.HandleFunc("POST /agent-pools/apool-test/mtls-certificates/apcert-test/actions/revoke", func(w http.ResponseWriter, r *http.Request) {
		revoked = true
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ctx := t.Context()
	r := &agentPoolMTLSCertificateResource{}
	r.ClientV2 = &scalr.Client{
		AgentPoolMTLSCertificate: agent_pool_mtls_certificate.New(client.NewHTTPClient(server.URL, "test")),
	}
	var schemaResp frameworkresource.SchemaResponse
	r.Schema(ctx, frameworkresource.SchemaRequest{}, &schemaResp)
	plan := tfsdk.Plan{Schema: schemaResp.Schema}
	data := agentPoolMTLSCertificateResourceModel{
		AgentPoolID:         types.StringValue("apool-test"),
		CSRPEM:              types.StringValue(testAccAgentPoolCSR(t)),
		ReplaceFingerprints: types.BoolValue(false),
		NotValidAfter:       types.StringUnknown(),
		Id:                  types.StringUnknown(),
		Fingerprint:         types.StringUnknown(),
		SerialNumber:        types.StringUnknown(),
		CertificatePEM:      types.StringUnknown(),
	}
	if diags := plan.Set(ctx, &data); diags.HasError() {
		t.Fatal(diags)
	}
	create := frameworkresource.CreateResponse{State: tfsdk.State{Schema: schemaResp.Schema}}
	r.Create(ctx, frameworkresource.CreateRequest{Plan: plan}, &create)
	if !create.Diagnostics.HasError() {
		t.Fatal("expected a certificate lookup error")
	}
	var state agentPoolMTLSCertificateResourceModel
	if diags := create.State.Get(ctx, &state); diags.HasError() {
		t.Fatal(diags)
	}
	if state.Fingerprint.ValueString() != fingerprint || !state.Id.IsNull() || !state.SerialNumber.IsNull() || !state.NotValidAfter.IsNull() {
		t.Fatal("expected a fingerprint and null metadata after a failed lookup")
	}
	var del frameworkresource.DeleteResponse
	r.Delete(ctx, frameworkresource.DeleteRequest{State: create.State}, &del)
	if del.Diagnostics.HasError() || !revoked {
		t.Fatalf("expected the issued certificate to be revoked: %v", del.Diagnostics)
	}
}

func TestAccScalrAgentPoolMTLSCertificateResource_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")
	csr, csr2 := testAccAgentPoolCSR(t), testAccAgentPoolCSR(t)
	// An offset tests that the configured spelling is kept. Scalr limits the lifetime, so the
	// expiry is a few days ahead.
	expiry := time.Now().Add(72 * time.Hour)
	notValidAfter := expiry.In(time.FixedZone("", 2*60*60)).Format(time.RFC3339)
	utcExpiry := expiry.UTC().Format(time.RFC3339)
	var poolID, fingerprint string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckAgentPoolMTLS(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrAgentPoolMTLSCertificateDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccScalrAgentPoolMTLSCertificateConfig(name, csr, "tomorrow"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("must be a time in RFC 3339 format"),
			},
			{
				Config: testAccScalrAgentPoolMTLSCertificateConfig(name, csr, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("scalr_agent_pool_mtls_certificate.test", "id"),
					resource.TestCheckResourceAttrPair(
						"scalr_agent_pool_mtls_certificate.test", "agent_pool_id", "scalr_agent_pool.test", "id",
					),
					resource.TestMatchResourceAttr(
						"scalr_agent_pool_mtls_certificate.test", "certificate_pem", regexp.MustCompile("^-----BEGIN CERTIFICATE-----"),
					),
					resource.TestMatchResourceAttr(
						"scalr_agent_pool_mtls_certificate.test", "fingerprint", regexp.MustCompile("^[0-9a-f]{64}$"),
					),
					resource.TestCheckResourceAttrSet("scalr_agent_pool_mtls_certificate.test", "serial_number"),
					resource.TestCheckResourceAttrSet("scalr_agent_pool_mtls_certificate.test", "not_valid_after"),
					resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.test", "replace_fingerprints", "false"),
				),
			},
			{
				Config:   testAccScalrAgentPoolMTLSCertificateConfig(name, csr, ""),
				PlanOnly: true,
			},
			{
				Config:      testAccScalrAgentPoolMTLSCertificateConfig(name, "invalid\n", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("valid PEM-encoded certificate signing request"),
			},
			{
				Config:      testAccScalrAgentPoolMTLSCertificateConfig(name, csr, "2000-01-01T00:00:00Z"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile("must be in the future"),
			},
			{
				Config: testAccScalrAgentPoolMTLSCertificateConfig(name, csr, notValidAfter),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("scalr_agent_pool_mtls_certificate.test", plancheck.ResourceActionReplace),
				}},
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.test", "not_valid_after", notValidAfter),
					testAccStoreAttr("scalr_agent_pool_mtls_certificate.test", "agent_pool_id", &poolID),
					testAccStoreAttr("scalr_agent_pool_mtls_certificate.test", "fingerprint", &fingerprint),
				),
			},
			{
				Config:   testAccScalrAgentPoolMTLSCertificateConfig(name, csr, notValidAfter),
				PlanOnly: true,
			},
			{
				Config: testAccScalrAgentPoolMTLSCertificateConfig(name, csr, utcExpiry),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("scalr_agent_pool_mtls_certificate.test", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.test", "not_valid_after", utcExpiry),
			},
			{
				// A certificate revoked outside Terraform stays in state: the same key is not signed again.
				PreConfig: func() { testAccRevokeAgentPoolMTLSCertificate(t, poolID, fingerprint) },
				Config:    testAccScalrAgentPoolMTLSCertificateConfig(name, csr, utcExpiry),
				PlanOnly:  true,
			},
			{
				// A new CSR replaces the revoked certificate.
				Config: testAccScalrAgentPoolMTLSCertificateConfig(name, csr2, utcExpiry),
				Check: func(s *terraform.State) error {
					revoked := fingerprint
					if err := testAccStoreAttr("scalr_agent_pool_mtls_certificate.test", "fingerprint", &fingerprint)(s); err != nil {
						return err
					}
					if fingerprint == revoked {
						return fmt.Errorf("the revoked certificate %s was not replaced", revoked)
					}
					return nil
				},
			},
			{
				// Removing the certificate while the pool stays revokes it.
				Config: testAccScalrAgentPoolMTLSCertificatePoolConfig(name),
				Check: func(_ *terraform.State) error {
					return testAccCheckAgentPoolMTLSCertificateActive(poolID, fingerprint, false)
				},
			},
		},
	})
}

// testAccRevokeAgentPoolMTLSCertificate revokes a certificate outside Terraform.
func testAccRevokeAgentPoolMTLSCertificate(t *testing.T, agentPoolID, fingerprint string) {
	t.Helper()
	scalrClient := createScalrClientV2()
	certs, err := scalrClient.AgentPoolMTLSCertificate.ListMtlsCertificates(
		ctx, agentPoolID, &agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, cert := range certs {
		if cert.Attributes.Fingerprint != fingerprint {
			continue
		}
		if err := scalrClient.AgentPoolMTLSCertificate.RevokeMtlsCertificate(ctx, agentPoolID, cert.ID); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("agent pool %s has no certificate with the fingerprint %s", agentPoolID, fingerprint)
}

// testAccAgentPoolCSR returns a PEM CSR for a new EC P-256 key.
func testAccAgentPoolCSR(t *testing.T) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(
		rand.Reader, &x509.CertificateRequest{Subject: pkix.Name{CommonName: "agent-pool"}}, key,
	)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}))
}

func testAccCheckScalrAgentPoolMTLSCertificateDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "scalr_agent_pool_mtls_certificate" {
			continue
		}
		err := testAccCheckAgentPoolMTLSCertificateActive(rs.Primary.Attributes["agent_pool_id"], rs.Primary.Attributes["fingerprint"], false)
		if err != nil {
			return err
		}
	}
	return nil
}

func testAccScalrAgentPoolMTLSCertificatePoolConfig(name string) string {
	return fmt.Sprintf(`
resource "scalr_agent_pool" "test" {
  name       = %q
  account_id = %q
}`, name, defaultAccount)
}

func testAccScalrAgentPoolMTLSCertificateConfig(name, csr, notValidAfter string) string {
	notValidAfterArg := ""
	if notValidAfter != "" {
		notValidAfterArg = fmt.Sprintf("not_valid_after = %q", notValidAfter)
	}
	return fmt.Sprintf(`
resource "scalr_agent_pool" "test" {
  name       = %q
  account_id = %q
}

resource "scalr_agent_pool_mtls_certificate" "test" {
  agent_pool_id = scalr_agent_pool.test.id
  csr_pem       = <<-EOT
%sEOT
  %s
}`, name, defaultAccount, csr, notValidAfterArg)
}

func TestAccScalrAgentPoolMTLSCertificateResource_rotation(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")
	csrA, csrA2, csrB, csrC := testAccAgentPoolCSR(t), testAccAgentPoolCSR(t), testAccAgentPoolCSR(t), testAccAgentPoolCSR(t)
	var poolID, fpA, fpA2, fpB string

	two := []testAccAgentPoolCert{{"a", csrA, false}, {"b", csrB, false}}
	rotated := []testAccAgentPoolCert{{"a", csrA2, false}, {"b", csrB, false}}
	replacing := []testAccAgentPoolCert{{"a", csrA2, false}, {"b", csrB, false}, {"c", csrC, true}}
	reset := []testAccAgentPoolCert{{"a", csrA2, false}, {"b", csrB, false}, {"c", csrC, false}}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheckAgentPoolMTLS(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrAgentPoolMTLSCertificateDestroy,
		Steps: []resource.TestStep{
			{
				// Certificates that keep the others active live side by side.
				Config: testAccScalrAgentPoolMTLSCertificatesConfig(name, two),
				Check: resource.ComposeTestCheckFunc(
					testAccStoreAttr("scalr_agent_pool.test", "id", &poolID),
					testAccStoreAttr("scalr_agent_pool_mtls_certificate.a", "fingerprint", &fpA),
					testAccStoreAttr("scalr_agent_pool_mtls_certificate.b", "fingerprint", &fpB),
					func(_ *terraform.State) error { return testAccCheckAgentPoolMTLSCertificateActive(poolID, fpA, true) },
				),
			},
			{
				Config:   testAccScalrAgentPoolMTLSCertificatesConfig(name, two),
				PlanOnly: true,
			},
			{
				// A new CSR replaces the certificate: the old one is revoked, the other one stays.
				Config: testAccScalrAgentPoolMTLSCertificatesConfig(name, rotated),
				Check: resource.ComposeTestCheckFunc(
					testAccStoreAttr("scalr_agent_pool_mtls_certificate.a", "fingerprint", &fpA2),
					func(_ *terraform.State) error {
						if fpA2 == fpA {
							return fmt.Errorf("the certificate %s was not signed again for the new CSR", fpA)
						}
						if err := testAccCheckAgentPoolMTLSCertificateActive(poolID, fpA, false); err != nil {
							return err
						}
						return testAccCheckAgentPoolMTLSCertificateActive(poolID, fpB, true)
					},
				),
			},
			{
				// A certificate with replace_fingerprints revokes the others. They stay in state.
				Config: testAccScalrAgentPoolMTLSCertificatesConfig(name, replacing),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.c", "replace_fingerprints", "true"),
					func(_ *terraform.State) error {
						if err := testAccCheckAgentPoolMTLSCertificateActive(poolID, fpA2, false); err != nil {
							return err
						}
						return testAccCheckAgentPoolMTLSCertificateActive(poolID, fpB, false)
					},
				),
			},
			{
				Config: testAccScalrAgentPoolMTLSCertificatesConfig(name, reset),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction("scalr_agent_pool_mtls_certificate.c", plancheck.ResourceActionUpdate),
				}},
				Check: resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.c", "replace_fingerprints", "false"),
			},
		},
	})
}

type testAccAgentPoolCert struct {
	name                string
	csr                 string
	replaceFingerprints bool
}

func testAccScalrAgentPoolMTLSCertificatesConfig(name string, certs []testAccAgentPoolCert) string {
	config := testAccScalrAgentPoolMTLSCertificatePoolConfig(name)
	for _, c := range certs {
		config += fmt.Sprintf(`

resource "scalr_agent_pool_mtls_certificate" %q {
  agent_pool_id        = scalr_agent_pool.test.id
  replace_fingerprints = %t
  csr_pem              = <<-EOT
%sEOT
}`, c.name, c.replaceFingerprints, c.csr)
	}
	return config
}

// testAccCheckAgentPoolMTLSCertificateActive fails when the certificate is not in the wanted state.
// A pool that no longer exists has no active certificates.
func testAccCheckAgentPoolMTLSCertificateActive(agentPoolID, fingerprint string, want bool) error {
	certs, err := createScalrClientV2().AgentPoolMTLSCertificate.ListMtlsCertificates(
		ctx, agentPoolID, &agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
	)
	if errors.Is(err, client.ErrNotFound) && !want {
		return nil
	}
	if err != nil {
		return err
	}
	active := false
	for _, cert := range certs {
		if cert.Attributes.Fingerprint == fingerprint && cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusActive {
			active = true
		}
	}
	if active != want {
		return fmt.Errorf("agent pool %s certificate %s: active is %t, want %t", agentPoolID, fingerprint, active, want)
	}
	return nil
}

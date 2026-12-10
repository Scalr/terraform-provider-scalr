package provider

import (
	"errors"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/scalr/go-scalr/v2/scalr/client"
	"github.com/scalr/go-scalr/v2/scalr/ops/agent_pool_mtls_certificate"
	"github.com/scalr/go-scalr/v2/scalr/schemas"
)

func TestCertificateFingerprint(t *testing.T) {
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

func TestAccScalrAgentPoolMTLSCertificateResource_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")
	csr := testAccAgentPoolCSR(t)
	// An offset tests that the configured spelling is kept. Scalr limits the lifetime, so the
	// expiry is a few days ahead.
	notValidAfter := time.Now().Add(72 * time.Hour).In(time.FixedZone("", 2*60*60)).Format(time.RFC3339)
	var poolID, fingerprint string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV5ProviderFactories: protoV5ProviderFactories(t),
		CheckDestroy:             testAccCheckScalrAgentPoolMTLSCertificateDestroy,
		Steps: []resource.TestStep{
			{
				Config:      testAccScalrAgentPoolMTLSCertificateConfig(name, csr, "tomorrow"),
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
				Config: testAccScalrAgentPoolMTLSCertificateConfig(name, csr, notValidAfter),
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
				// A certificate revoked outside Terraform is signed again.
				PreConfig: func() { testAccRevokeAgentPoolMTLSCertificate(t, poolID, fingerprint) },
				Config:    testAccScalrAgentPoolMTLSCertificateConfig(name, csr, notValidAfter),
				Check: func(s *terraform.State) error {
					revoked := fingerprint
					if err := testAccStoreAttr("scalr_agent_pool_mtls_certificate.test", "fingerprint", &fingerprint)(s); err != nil {
						return err
					}
					if fingerprint == revoked {
						return fmt.Errorf("the revoked certificate %s was not signed again", revoked)
					}
					return nil
				},
			},
			{
				// Removing the certificate while the pool stays revokes it.
				Config: testAccScalrAgentPoolMTLSCertificatePoolConfig(name),
				Check: func(_ *terraform.State) error {
					return testAccCheckAgentPoolMTLSCertificateInactive(poolID, fingerprint)
				},
			},
		},
	})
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
		err := testAccCheckAgentPoolMTLSCertificateInactive(rs.Primary.Attributes["agent_pool_id"], rs.Primary.Attributes["fingerprint"])
		if err != nil {
			return err
		}
	}
	return nil
}

// testAccCheckAgentPoolMTLSCertificateInactive fails when the certificate is still active.
func testAccCheckAgentPoolMTLSCertificateInactive(agentPoolID, fingerprint string) error {
	certs, err := createScalrClientV2().AgentPoolMTLSCertificate.ListMtlsCertificates(
		ctx, agentPoolID, &agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
	)
	if err != nil {
		// The agent pool is destroyed together with its certificates.
		if errors.Is(err, client.ErrNotFound) {
			return nil
		}
		return err
	}
	for _, cert := range certs {
		if cert.Attributes.Fingerprint == fingerprint && cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusActive {
			return fmt.Errorf("agent pool certificate %s is still active", cert.ID)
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

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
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
					func(_ *terraform.State) error { return testAccCheckAgentPoolMTLSCertificateActive(poolID, fpA) },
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
						if err := testAccCheckAgentPoolMTLSCertificateInactive(poolID, fpA); err != nil {
							return err
						}
						return testAccCheckAgentPoolMTLSCertificateActive(poolID, fpB)
					},
				),
			},
			{
				// A certificate with replace_fingerprints revokes the others, so they are planned again.
				Config:             testAccScalrAgentPoolMTLSCertificatesConfig(name, replacing),
				ExpectNonEmptyPlan: true,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("scalr_agent_pool_mtls_certificate.c", "replace_fingerprints", "true"),
					func(_ *terraform.State) error {
						if err := testAccCheckAgentPoolMTLSCertificateInactive(poolID, fpA2); err != nil {
							return err
						}
						return testAccCheckAgentPoolMTLSCertificateInactive(poolID, fpB)
					},
				),
			},
		},
	})
}

type testAccAgentPoolCert struct {
	name                string
	csr                 string
	replaceFingerprints bool
}

// testAccCheckAgentPoolMTLSCertificateActive fails when the certificate is not active.
func testAccCheckAgentPoolMTLSCertificateActive(agentPoolID, fingerprint string) error {
	certs, err := createScalrClientV2().AgentPoolMTLSCertificate.ListMtlsCertificates(
		ctx, agentPoolID, &agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
	)
	if err != nil {
		return err
	}
	for _, cert := range certs {
		if cert.Attributes.Fingerprint == fingerprint && cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusActive {
			return nil
		}
	}
	return fmt.Errorf("agent pool %s has no active certificate with the fingerprint %s", agentPoolID, fingerprint)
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

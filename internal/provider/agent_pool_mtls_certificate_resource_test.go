package provider

import (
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

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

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

func TestAccScalrAgentPoolMTLSCertificateResource_basic(t *testing.T) {
	name := acctest.RandomWithPrefix("test-mtls-pool")
	csr := testAccAgentPoolCSR(t)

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
				),
			},
			{
				Config:   testAccScalrAgentPoolMTLSCertificateConfig(name, csr, ""),
				PlanOnly: true,
			},
		},
	})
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
	scalrClient := createScalrClientV2()

	for _, rs := range s.RootModule().Resources {
		if rs.Type != "scalr_agent_pool_mtls_certificate" {
			continue
		}

		fingerprint := rs.Primary.Attributes["fingerprint"]
		certs, err := scalrClient.AgentPoolMTLSCertificate.ListMtlsCertificates(
			ctx,
			rs.Primary.Attributes["agent_pool_id"],
			&agent_pool_mtls_certificate.ListMtlsCertificatesOptions{Query: fingerprint},
		)
		if err != nil {
			// The agent pool is destroyed together with its certificates.
			continue
		}
		for _, cert := range certs {
			if cert.Attributes.Fingerprint == fingerprint && cert.Attributes.Status == schemas.AgentPoolMTLSCertificateStatusActive {
				return fmt.Errorf("agent pool certificate %s is still active", cert.ID)
			}
		}
	}

	return nil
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

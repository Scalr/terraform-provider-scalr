package stringvalidation

import (
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

var _ validator.String = stringIsValidCSRValidator{}

type stringIsValidCSRValidator struct{}

func (v stringIsValidCSRValidator) Description(_ context.Context) string {
	return "must be a valid PEM-encoded certificate signing request"
}

func (v stringIsValidCSRValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v stringIsValidCSRValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	block := DecodeSignedPEM(req.ConfigValue.ValueString())
	if block != nil && (block.Type == "CERTIFICATE REQUEST" || block.Type == "NEW CERTIFICATE REQUEST") {
		// Scalr also accepts keys Go cannot parse, including explicit EC parameters.
		// Leave signature verification to the server for those keys.
		csr, err := x509.ParseCertificateRequest(block.Bytes)
		if err != nil {
			return
		}
		if err := csr.CheckSignature(); err == nil || errors.Is(err, x509.ErrUnsupportedAlgorithm) {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid certificate signing request", "The value "+v.Description(ctx)+".")
}

func StringIsValidCSR() validator.String {
	return stringIsValidCSRValidator{}
}

// DecodeSignedPEM checks the shared outer structure of certificates and CSRs
// without requiring Go to support the embedded public key.
func DecodeSignedPEM(value string) *pem.Block {
	block, _ := pem.Decode([]byte(value))
	if block == nil {
		return nil
	}
	var signed struct {
		Data      asn1.RawValue
		Algorithm pkix.AlgorithmIdentifier
		Signature asn1.BitString
	}
	rest, err := asn1.Unmarshal(block.Bytes, &signed)
	if err != nil || len(rest) != 0 || signed.Data.Tag != asn1.TagSequence || signed.Signature.BitLength == 0 {
		return nil
	}
	return block
}

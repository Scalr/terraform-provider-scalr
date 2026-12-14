resource "scalr_agent_pool" "example" {
  name = "agent-pool-name"
}

# The private key is stored in the Terraform state in plain text. To keep it out of state,
# generate the key and the CSR on the agent host and pass the CSR only.
resource "tls_private_key" "agent" {
  algorithm   = "ECDSA"
  ecdsa_curve = "P256"
}

resource "tls_cert_request" "agent" {
  private_key_pem = tls_private_key.agent.private_key_pem

  subject {
    common_name = "agent-pool"
  }
}

resource "scalr_agent_pool_mtls_certificate" "example" {
  agent_pool_id = scalr_agent_pool.example.id
  csr_pem       = tls_cert_request.agent.cert_request_pem

  lifecycle {
    create_before_destroy = true
  }
}

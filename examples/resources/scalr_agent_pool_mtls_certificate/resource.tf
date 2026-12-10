resource "scalr_agent_pool" "example" {
  name = "agent-pool-name"
}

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
}

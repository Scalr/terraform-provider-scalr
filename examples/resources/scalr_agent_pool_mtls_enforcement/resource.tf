resource "scalr_agent_pool" "example" {
  name = "agent-pool-name"
}

resource "scalr_agent_pool_mtls_enforcement" "example" {
  agent_pool_id = scalr_agent_pool.example.id
}

# Terraform creates the token after enforcement is on, so the token points the agent to the
# mTLS host of the account. replace_triggered_by also replaces a token that existed before.
resource "scalr_agent_pool_token" "example" {
  agent_pool_id = scalr_agent_pool_mtls_enforcement.example.agent_pool_id
  description   = "Agent token"

  lifecycle {
    replace_triggered_by = [scalr_agent_pool_mtls_enforcement.example]
  }
}

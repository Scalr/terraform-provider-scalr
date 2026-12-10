resource "scalr_agent_pool" "example" {
  name = "agent-pool-name"
}

resource "scalr_agent_pool_mtls_enforcement" "example" {
  agent_pool_id = scalr_agent_pool.example.id
}

# Created after enforcement is on, so the agent connects to the mTLS host of the account.
resource "scalr_agent_pool_token" "example" {
  agent_pool_id = scalr_agent_pool_mtls_enforcement.example.agent_pool_id
  description   = "Agent token"
}

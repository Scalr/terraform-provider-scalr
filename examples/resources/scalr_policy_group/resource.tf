resource "scalr_policy_group" "example" {
  name            = "instance_types"
  opa_version     = "0.29.4"
  account_id      = "acc-xxxxxxxxxx"
  vcs_provider_id = "vcs-xxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
    path       = "policies/instance"
    branch     = "dev"
  }
}

# Pinned to a Git tag: pushes to the repository do not change the policies
# until the tag is replaced with another one.
resource "scalr_policy_group" "pinned" {
  name            = "instance_types_pinned"
  account_id      = "acc-xxxxxxxxxx"
  vcs_provider_id = "vcs-xxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
    path       = "policies/instance"
    tag        = "v1.4.0"
  }
}

# Evaluated only in the production workspaces that carry one of the given tags.
resource "scalr_policy_group" "conditional" {
  name            = "instance_types_production"
  account_id      = "acc-xxxxxxxxxx"
  vcs_provider_id = "vcs-xxxxxxxxxx"
  vcs_repo {
    identifier = "org/repo"
    path       = "policies/instance"
  }
  conditions {
    strategy          = "all"
    environment_types = ["production"]
    tag_ids           = ["tag-xxxxxxxxxx", "tag-yyyyyyyyyy"]
  }
}

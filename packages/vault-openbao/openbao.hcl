# Secrets vault of the development stack: holds the token of each agent the deployer runs, at agent-tokens/<agent>,
# and the access of each company tool, at company-tools/<tool>. The deployer writes the token when it starts the agent
# and reads the access of the agent's tools; the company's chat reads the token to call the agent.
# Docs: https://openbao.org/docs/configuration/ (v2.7.3).

ui = false
api_addr = "http://openbao:8200"

listener "tcp" {
  address     = "0.0.0.0:8200"
  tls_disable = true
}

# Connection string in BAO_PG_CONNECTION_URL, set by Compose.
storage "postgresql" {}

# Auto-unseal with a key given by Compose: required by self-initialization, and no one unseals by hand.
seal "static" {
  current_key_id = "dev-1"
  current_key    = "env://BAO_STATIC_SEAL_KEY"
}

# Runs once, on an empty storage; the root token is revoked afterwards.
# Docs: https://openbao.org/docs/configuration/self-init/
initialize "agent-tokens" {
  # Version 1: the chat reads agent-tokens/<agent> with its "token" field, without the kv v2 data/ prefix.
  request "mount-agent-tokens" {
    operation = "update"
    path      = "sys/mounts/agent-tokens"
    data = {
      type    = "kv"
      options = { version = "1" }
    }
  }
}

# One entry per company tool, one key per variable of its toolset, entered by the IT.
initialize "company-tools" {
  request "mount-company-tools" {
    operation = "update"
    path      = "sys/mounts/company-tools"
    data = {
      type    = "kv"
      options = { version = "2" }
    }
  }
}

# The deployer's own credential: it writes and deletes the tokens, and reads the access of the company tools to give
# each agent the access of its own tools.
initialize "agent-deployer" {
  request "manage-agent-tokens" {
    operation = "update"
    path      = "sys/policies/acl/agent-deployer"
    data = {
      policy = "path \"agent-tokens/*\" { capabilities = [\"create\", \"update\", \"read\", \"delete\"] }\npath \"company-tools/data/*\" { capabilities = [\"read\"] }"
    }
  }
  request "agent-deployer-token" {
    operation = "update"
    path      = "auth/token/create"
    data = {
      id       = "dev-agent-deployer-vault-token"
      policies = ["agent-deployer"]
      ttl      = "768h"
      # A child of the root token would be revoked with it at the end of the initialization.
      no_parent = true
    }
  }
}

# The integration tests stand in for the chat, which reads the agents' tokens, and for the IT, which enters and removes
# the access of the company tools.
initialize "integration-tests" {
  request "chat-and-it" {
    operation = "update"
    path      = "sys/policies/acl/integration-tests"
    data = {
      policy = "path \"agent-tokens/*\" { capabilities = [\"read\"] }\npath \"company-tools/data/*\" { capabilities = [\"create\", \"update\"] }\npath \"company-tools/metadata/*\" { capabilities = [\"delete\"] }"
    }
  }
  request "integration-tests-token" {
    operation = "update"
    path      = "auth/token/create"
    data = {
      id        = "dev-integration-tests-vault-token"
      policies  = ["integration-tests"]
      ttl       = "768h"
      no_parent = true
    }
  }
}

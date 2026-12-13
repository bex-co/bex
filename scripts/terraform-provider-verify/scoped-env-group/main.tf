# An environment group managed by a key that may not read its values
# (w22/m1043 t003). Render's pinned envGroup omits envVars and secretFiles for
# such a key, and provider PR #120 (internal/provider/envgroup/models.go at
# the pinned commit) keeps the values state already holds. Each run starts
# from an empty directory with this file, RENDER_HOST and RENDER_OWNER_ID set:
#
#   RENDER_API_KEY=<All>                        terraform apply -var generated=true
#       a value, a generated value and a secret file
#   RENDER_API_KEY=<env_groups: read>           terraform plan -detailed-exitcode
#       exit 0: the plan is empty
#   RENDER_API_KEY=<env_groups: read>           terraform apply -refresh-only
#       state's values, the generated one included, are unchanged
#   RENDER_API_KEY=<env_groups: read_write, env_group_values: write>, in a new
#   directory:
#     terraform apply                           stored values only: applies,
#                                               and a second plan is empty
#     terraform apply -var generated=true       "Unable to read generated
#                                               environment variable", on an
#                                               update and on a create
#   RENDER_API_KEY=<env_groups: read>, in a new directory:
#     terraform import render_env_group.group <id>
#                                               imports env_vars and
#                                               secret_files as null; the next
#                                               plan would write them again
#     data "render_env_group" { id = <id> }     "Unable to read environment
#                                               group secrets"
#
# Destroy each with the key that created it.
terraform {
  required_providers {
    render = {
      source  = "render-oss/render"
      version = "1.9.2"
    }
  }
}

variable "name" {
  type    = string
  default = "tf-scoped-env-group"
}

variable "generated" {
  type    = bool
  default = false
}

resource "render_env_group" "group" {
  name = var.name
  env_vars = {
    for key, env_var in {
      STORED    = { value = "stored-value", generate_value = null }
      GENERATED = { value = null, generate_value = true }
    } : key => env_var if key == "STORED" || var.generated
  }
  secret_files = {
    "settings.json" = { content = "{\"stored\":true}" }
  }
}

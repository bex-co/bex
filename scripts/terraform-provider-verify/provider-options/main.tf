# The provider options no upstream test grades against a live API
# (w22/m1042 t004): wait_for_deploy_completion and
# skip_deploy_after_service_update. One image web service, applied with -var:
#
#   terraform apply -var wait_for_deploy_completion=true
#       returns once the service's first deploy is live
#   terraform apply -var wait_for_deploy_completion=true -var start_command=false
#       a deploy that cannot go live: apply fails with "deploy failed"
#   terraform apply -var skip_deploy_after_service_update=true -var env_value=two
#       an update that starts no deploy
#   terraform apply -var env_value=three
#       the same update without the option starts one deploy
#
# Count the deploys with GET /v1/services/{id}/deploys before and after each
# update. RENDER_HOST, RENDER_API_KEY and RENDER_OWNER_ID come from the
# environment, as in the rest of the harness.
terraform {
  required_providers {
    render = {
      source  = "render-oss/render"
      version = "1.9.2"
    }
  }
}

variable "wait_for_deploy_completion" {
  type    = bool
  default = false
}

variable "skip_deploy_after_service_update" {
  type    = bool
  default = false
}

variable "start_command" {
  type    = string
  default = null
}

variable "env_value" {
  type    = string
  default = "one"
}

provider "render" {
  wait_for_deploy_completion       = var.wait_for_deploy_completion
  skip_deploy_after_service_update = var.skip_deploy_after_service_update
}

resource "render_web_service" "web" {
  name          = "tf-provider-options-web"
  plan          = "starter"
  region        = "frankfurt"
  start_command = var.start_command
  runtime_source = {
    image = {
      image_url = "docker.io/library/nginx"
      tag       = "latest"
    }
  }
  env_vars = {
    OPTION_CHECK = { value = var.env_value }
  }
}

output "service_id" {
  value = render_web_service.web.id
}

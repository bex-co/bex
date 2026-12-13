# The data sources upstream never tests (w22/m1042 t003): each reads a
# resource this configuration creates, and the harness compares every
# attribute the two share. Image services, so no build or repository fetch.
resource "render_project" "project" {
  name = "tf-supp-data-project"
  environments = {
    "production" = {
      name             = "production"
      protected_status = "unprotected"
    }
  }
}

resource "render_background_worker" "worker" {
  name           = "tf-supp-data-worker"
  plan           = "starter"
  region         = "frankfurt"
  environment_id = render_project.project.environments["production"].id
  runtime_source = {
    image = {
      image_url = "docker.io/library/nginx"
      tag       = "latest"
    }
  }
  env_vars = {
    KEY1 = { value = "val1" }
  }
}

resource "render_cron_job" "cron" {
  name          = "tf-supp-data-cron"
  plan          = "starter"
  region        = "frankfurt"
  schedule      = "0 0 1 1 *"
  start_command = "echo cron"
  runtime_source = {
    image = {
      image_url = "docker.io/library/busybox"
      tag       = "latest"
    }
  }
}

resource "render_private_service" "private" {
  name   = "tf-supp-data-private"
  plan   = "starter"
  region = "frankfurt"
  runtime_source = {
    image = {
      image_url = "docker.io/library/nginx"
      tag       = "latest"
    }
  }
}

resource "render_webhook" "webhook" {
  name         = "tf-supp-data-webhook"
  url          = "https://example.com/tf-supp-webhook"
  enabled      = true
  event_filter = ["deploy_ended"]
}

data "render_project" "project" {
  id = render_project.project.id
}

data "render_background_worker" "worker" {
  id = render_background_worker.worker.id
}

data "render_cron_job" "cron" {
  id = render_cron_job.cron.id
}

data "render_private_service" "private" {
  id = render_private_service.private.id
}

data "render_webhook" "webhook" {
  id = render_webhook.webhook.id
}

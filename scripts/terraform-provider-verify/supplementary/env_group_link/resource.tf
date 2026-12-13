# render_env_group_link and both env-group data sources against a real API
# (w22/m1042 t003): upstream tests them only against a fake server.
resource "render_web_service" "web" {
  name   = "tf-supp-link-web"
  plan   = "starter"
  region = "frankfurt"
  runtime_source = {
    image = {
      image_url = "docker.io/library/nginx"
      tag       = "latest"
    }
  }
}

resource "render_env_group" "group" {
  name = "tf-supp-link-group"
  env_vars = {
    KEY1 = { value = "val1" }
  }
  secret_files = {
    "file1.txt" = { content = "content1" }
  }
}

resource "render_env_group_link" "link" {
  env_group_id = render_env_group.group.id
  service_ids  = [render_web_service.web.id]
}

data "render_env_group" "group" {
  id = render_env_group.group.id
}

data "render_env_group_link" "link" {
  env_group_id = render_env_group_link.link.env_group_id
}

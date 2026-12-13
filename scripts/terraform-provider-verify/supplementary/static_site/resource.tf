# render_static_site with previews off (w22/m1042 t003): the resource's one
# upstream test sets previews.generation = "automatic", the PR-previews
# non-goal, so nothing else of it had a live grade. Routes, headers, a custom
# domain, env vars and a build filter. No data source: at the pin
# `data "render_static_site"` fails inside the provider before any request
# (Value Conversion Error: its model has `ip_allow_list`, its schema does not),
# and a configuration holding one cannot even be destroyed.
resource "render_static_site" "site" {
  name          = "tf-supp-static-site"
  repo_url      = "https://github.com/render-examples/create-react-app"
  branch        = "master"
  build_command = "yarn install && yarn build"
  publish_path  = "build"
  auto_deploy   = false

  build_filter = {
    paths         = ["src/**", "public/**"]
    ignored_paths = ["src/**/*.test.js"]
  }

  env_vars = {
    SITE_TITLE = { value = "Run O" }
  }

  headers = [
    { name = "X-Frame-Options", value = "SAMEORIGIN", path = "/*" },
    { name = "Cache-Control", value = "max-age=31536000", path = "/static/*" },
  ]

  routes = [
    { source = "/old-page", destination = "/new-page", type = "redirect" },
    { source = "/app/*", destination = "/index.html", type = "rewrite" },
  ]

  custom_domains = [
    { name = "tf-supp-static.example.com" },
  ]

  previews = {
    generation = "off"
  }

  notification_override = {
    preview_notifications_enabled = "false"
    notifications_to_send         = "failure"
  }
}

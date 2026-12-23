# The two registries whose credential names no host (w27/m1136): Render's
# resource has no field for one, and the registry example uses a registry
# with a fixed host. The logins are dummies and nothing here contacts a
# registry; no image is pulled.
resource "render_registry_credential" "ecr" {
  name       = "tf-supp-registry-ecr"
  registry   = "AWS_ECR"
  username   = "123456789012"
  auth_token = "tf-supp-not-a-token"
}

resource "render_registry_credential" "google" {
  name       = "tf-supp-registry-google"
  registry   = "GOOGLE_ARTIFACT"
  username   = "_json_key"
  auth_token = "tf-supp-not-a-token"
}

data "render_registry_credential" "ecr" {
  id = render_registry_credential.ecr.id
}

data "render_registry_credential" "google" {
  id = render_registry_credential.google.id
}

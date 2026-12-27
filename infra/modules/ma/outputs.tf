output "data_bucket" {
  value = google_storage_bucket.data.name
}

output "deployer_email" {
  value = google_service_account.deployer.email
}

output "api_service_account" {
  value = google_service_account.api.email
}

output "workload_identity_provider" {
  description = "Paste into GitHub Actions: google-github-actions/auth workload_identity_provider"
  value       = google_iam_workload_identity_pool_provider.github.name
}

output "registry" {
  value = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.ma.repository_id}"
}

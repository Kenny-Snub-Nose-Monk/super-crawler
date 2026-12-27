# Ma 在一個 GCP 專案裡需要的東西（staging 與 prod 各套一次）。
#
# 階段 0／1 只放搬遷需要的：資料 bucket、容器 registry、GitHub 部署身分（WIF）、
# Cloud Run 的執行身分。Vertex AI、Firestore 等到階段 2 才開，現在不開就不會被誤用。
# Firebase Hosting 第一次要在網頁上同意條款，不在這裡建（見 infra/README.md）。

locals {
  apis = [
    "artifactregistry.googleapis.com",
    "firebase.googleapis.com",
    "firebasehosting.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "logging.googleapis.com",
    "monitoring.googleapis.com",
    "run.googleapis.com",
    "serviceusage.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ]
}

resource "google_project_service" "apis" {
  for_each           = toset(local.apis)
  project            = var.project_id
  service            = each.value
  disable_on_destroy = false
}

# --- 資料：每週爬蟲快照、之後的搜尋版本包 ------------------------------------
resource "google_storage_bucket" "data" {
  project                     = var.project_id
  name                        = "${var.project_id}-data"
  location                    = var.region
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  versioning {
    enabled = true
  }

  # 被覆蓋或刪掉的舊版本保留一年
  lifecycle_rule {
    condition {
      days_since_noncurrent_time = 365
      with_state                 = "ARCHIVED"
    }
    action {
      type = "Delete"
    }
  }

  labels = var.labels
}

# --- 容器映像（Go 搜尋 API） -------------------------------------------------
resource "google_artifact_registry_repository" "ma" {
  project       = var.project_id
  location      = var.region
  repository_id = "ma"
  format        = "DOCKER"
  description   = "Ma container images"
  labels        = var.labels

  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 10
    }
  }
  cleanup_policies {
    id     = "delete-old"
    action = "DELETE"
    condition {
      older_than = "2592000s" # 30 天
    }
  }

  depends_on = [google_project_service.apis]
}

# --- 身分 --------------------------------------------------------------------
# GitHub Actions 部署用（不發金鑰，靠 WIF 換短期憑證）
resource "google_service_account" "deployer" {
  project      = var.project_id
  account_id   = "gh-deployer"
  display_name = "GitHub Actions deployer"
  depends_on   = [google_project_service.apis]
}

# Cloud Run 上的搜尋 API 執行身分（階段 1 只讀資料 bucket）
resource "google_service_account" "api" {
  project      = var.project_id
  account_id   = "ma-api"
  display_name = "Ma search API runtime"
  depends_on   = [google_project_service.apis]
}

resource "google_iam_workload_identity_pool" "github" {
  project                   = var.project_id
  workload_identity_pool_id = "github"
  display_name              = "GitHub Actions"
  depends_on                = [google_project_service.apis]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  project                            = var.project_id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "github-oidc"
  display_name                       = "GitHub OIDC"

  attribute_mapping = {
    "google.subject"       = "assertion.sub"
    "attribute.repository" = "assertion.repository"
    "attribute.ref"        = "assertion.ref"
  }

  # 只有這個 repo 換得到憑證；prod 另外限定 main 分支
  attribute_condition = var.allowed_ref == null ? "assertion.repository == '${var.github_repo}'" : "assertion.repository == '${var.github_repo}' && assertion.ref == '${var.allowed_ref}'"

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }
}

resource "google_service_account_iam_member" "deployer_wif" {
  service_account_id = google_service_account.deployer.name
  role               = "roles/iam.workloadIdentityUser"
  member             = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository/${var.github_repo}"
}

# --- 部署身分的權限 ------------------------------------------------------------
resource "google_storage_bucket_iam_member" "deployer_data" {
  bucket = google_storage_bucket.data.name
  role   = "roles/storage.objectAdmin"
  member = "serviceAccount:${google_service_account.deployer.email}"
}

resource "google_storage_bucket_iam_member" "api_data" {
  bucket = google_storage_bucket.data.name
  role   = "roles/storage.objectViewer"
  member = "serviceAccount:${google_service_account.api.email}"
}

resource "google_artifact_registry_repository_iam_member" "deployer_push" {
  project    = var.project_id
  location   = var.region
  repository = google_artifact_registry_repository.ma.repository_id
  role       = "roles/artifactregistry.writer"
  member     = "serviceAccount:${google_service_account.deployer.email}"
}

resource "google_project_iam_member" "deployer_roles" {
  for_each = toset([
    "roles/firebasehosting.admin",
    "roles/run.admin",
    "roles/serviceusage.serviceUsageConsumer", # firebase CLI 部署前會查 Hosting API 有沒有開
  ])
  project = var.project_id
  role    = each.value
  member  = "serviceAccount:${google_service_account.deployer.email}"
}

# 部署 Cloud Run 時要能「以 ma-api 的身分」部署
resource "google_service_account_iam_member" "deployer_acts_as_api" {
  service_account_id = google_service_account.api.name
  role               = "roles/iam.serviceAccountUser"
  member             = "serviceAccount:${google_service_account.deployer.email}"
}

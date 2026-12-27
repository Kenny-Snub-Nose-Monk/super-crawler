terraform {
  required_version = ">= 1.9"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
  }
  # 狀態檔放在 prod 專案的 bucket（見 infra/README.md 的「第一次設定」）
  backend "gcs" {
    bucket = "nexus-ma-tfstate"
    prefix = "staging"
  }
}

provider "google" {
  project = "nexus-ma-staging"
  region  = "asia-east1"
}

module "ma" {
  source      = "../../modules/ma"
  project_id  = "nexus-ma-staging"
  github_repo = "Kenny-Snub-Nose-Monk/super-crawler"
  allowed_ref = null # staging：任何分支都能部署，方便驗收 PR
  labels      = { app = "ma", env = "staging" }
}

output "ma" {
  value = module.ma
}

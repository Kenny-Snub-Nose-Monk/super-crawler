terraform {
  required_version = ">= 1.9"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
  }
  backend "gcs" {
    bucket = "nexus-ma-tfstate"
    prefix = "prod"
  }
}

provider "google" {
  project               = "nexus-ma-prod"
  region                = "asia-east1"
  billing_project       = "nexus-ma-prod"
  user_project_override = true # 預算 API 要算在某個專案上
}

variable "billing_account" {
  type        = string
  description = "Billing account ID (XXXXXX-XXXXXX-XXXXXX), see terraform.tfvars"
}

module "ma" {
  source      = "../../modules/ma"
  project_id  = "nexus-ma-prod"
  github_repo = "Kenny-Snub-Nose-Monk/super-crawler"
  allowed_ref = "refs/heads/main" # prod：只有 main 能部署
  labels      = { app = "ma", env = "prod" }
}

# --- 預算告警：兩個專案合計，NT$480 與 NT$960（約 US$15／30）各通知一次 --------------------------
# 幣別必須和帳單帳戶一致（TWD），不然 API 會拒絕。
# 通知寄給帳單帳戶的管理員與使用者（GCP 預設行為）。
# 預算只會通知、不會停服務；真正的花費上限在程式與 Cloud Run 實例上限裡。
data "google_project" "staging" {
  project_id = "nexus-ma-staging"
}

data "google_project" "prod" {
  project_id = "nexus-ma-prod"
}

resource "google_project_service" "budgets" {
  project            = "nexus-ma-prod"
  service            = "billingbudgets.googleapis.com"
  disable_on_destroy = false
}

resource "google_billing_budget" "ma" {
  billing_account = var.billing_account
  display_name    = "Ma (staging + prod)"

  budget_filter {
    projects = [
      "projects/${data.google_project.staging.number}",
      "projects/${data.google_project.prod.number}",
    ]
    calendar_period = "MONTH"
  }

  amount {
    specified_amount {
      currency_code = "TWD"
      units         = "960"
    }
  }

  threshold_rules {
    threshold_percent = 0.5 # NT$480
  }
  threshold_rules {
    threshold_percent = 1.0 # NT$960
  }
  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "FORECASTED_SPEND" # 預估會超過 NT$960 時提早通知
  }

  depends_on = [google_project_service.budgets]
}

output "ma" {
  value = module.ma
}

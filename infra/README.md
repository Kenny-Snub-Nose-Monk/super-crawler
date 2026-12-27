# infra/ — Ma 的 GCP 資源

所有雲端資源都用 Terraform 建，不在主控台手動改。兩個環境共用 `modules/ma`：

| 目錄 | 專案 | 誰能部署 |
|---|---|---|
| `envs/staging` | `nexus-ma-staging` | 這個 repo 的任何分支（GitHub Actions + WIF） |
| `envs/prod` | `nexus-ma-prod` | 只有 `main` 分支；另外管預算告警 |

## 第一次設定（只做一次，已完成的打勾）

Terraform 管不到的前置步驟，用 gcloud 或網頁做：

1. 組織 `nexuscorp.io`（724586246728）與兩個專案已建立。
2. 兩個專案連到帳單帳戶：`gcloud billing projects link <project> --billing-account=<id>`
   執行的人要有帳單帳戶的 **Billing Account User**（連結專案）和 **Billing Account Costs Manager**（建預算），由帳單管理員授權。
3. 狀態檔 bucket：
   ```bash
   gcloud storage buckets create gs://nexus-ma-tfstate --project=nexus-ma-prod --location=asia-east1 --uniform-bucket-level-access --public-access-prevention
   gcloud storage buckets update gs://nexus-ma-tfstate --versioning
   ```
4. Firebase：在 https://console.firebase.google.com 「新增專案 → 選擇既有的 Google Cloud 專案」，兩個專案各做一次（第一次要本人同意條款）。
5. `terraform apply` 之後，把每個環境的 `workload_identity_provider` 輸出值設成 GitHub 的 repo variable（不是機密）。沒設定之前，`firebase.yml` 與 `snapshot.yml` 會略過那個環境：
   ```bash
   gh variable set STAGING_WIF_PROVIDER --body "$(terraform -chdir=infra/envs/staging output -json ma | jq -r .workload_identity_provider)"
   gh variable set PROD_WIF_PROVIDER --body "$(terraform -chdir=infra/envs/prod output -json ma | jq -r .workload_identity_provider)"
   ```
   prod 要有人按核准才部署的話，在 GitHub 的 Settings → Environments → prod 加 required reviewers。注意每週抓取後的自動部署也會跟著等核准。

## 平常怎麼用

```bash
gcloud auth login kenny.chen@nexuscorp.io --update-adc   # 公司帳號；用無痕視窗開網址
cd infra/envs/staging && terraform init && terraform plan
terraform apply
```

prod 的帳單帳戶 ID 放在 `envs/prod/terraform.tfvars`，內容是一行 `billing_account = "XXXXXX-XXXXXX-XXXXXX"`。這個 repo 是公開的，所以這個檔不進版控；換電腦時用 `gcloud billing accounts list` 查 ID 重建。

## 刻意還沒建的東西

Vertex AI、Firestore、spend cap、Cloud Run 服務本體都在階段 2 或 API 上線時才加，現在不開就不會被誤用或產生費用。

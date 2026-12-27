variable "project_id" {
  type = string
}

variable "region" {
  type    = string
  default = "asia-east1" # 台灣
}

variable "github_repo" {
  type        = string
  description = "owner/name of the repo allowed to deploy"
}

variable "allowed_ref" {
  type        = string
  default     = null
  description = "Only this git ref may deploy (e.g. refs/heads/main). null = any ref of the repo."
}

variable "labels" {
  type    = map(string)
  default = {}
}

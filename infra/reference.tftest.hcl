mock_provider "aws" {
  mock_data "aws_iam_policy_document" {
    defaults = { json = "{\"Version\":\"2012-10-17\",\"Statement\":[]}" }
  }
  mock_data "aws_caller_identity" {
    defaults = { account_id = "123456789012" }
  }
  mock_data "aws_availability_zones" {
    defaults = { names = ["us-east-2a", "us-east-2b"] }
  }
  mock_data "aws_partition" {
    defaults = { partition = "aws", dns_suffix = "amazonaws.com" }
  }
}

variables {
  region                     = "us-east-2"
  environment                = "staging"
  hostname                   = "shelf.example.invalid"
  certificate_arn            = "arn:aws:acm:us-east-2:123456789012:certificate/00000000-0000-4000-8000-000000000000"
  monthly_budget_usd         = 1
  alert_email                = "test@example.invalid"
  github_oidc_provider_arn   = "arn:aws:iam::123456789012:oidc-provider/token.actions.githubusercontent.com"
  github_environment_subject = "repo:example/shelf:environment:staging"
  oidc_issuer                = "https://login.example.invalid"
  oidc_client_id             = "mock"
}

run "bootstrap" {
  command = plan
  assert {
    condition     = length(aws_ecs_service.app) == 0 && length(aws_ecr_repository.image) == 1
    error_message = "Registry bootstrap must succeed before an image exists."
  }
  assert {
    condition     = !aws_db_instance.postgres.publicly_accessible && aws_db_instance.postgres.backup_retention_period == 7 && aws_db_instance.postgres.storage_encrypted
    error_message = "Database privacy, backup and encryption settings changed."
  }
}
run "rollout" {
  command = plan
  variables {
    image_digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
  }
  assert {
    condition     = aws_ecs_service.app["app"].desired_count == 0 && aws_ecs_service.app["app"].deployment_maximum_percent == 200
    error_message = "Migrations must precede serving and the service must permit overlapping revisions."
  }
}

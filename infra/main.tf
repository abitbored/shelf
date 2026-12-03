terraform {
  required_version = ">= 1.11, < 2.0"
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.100"
    }
  }
}

provider "aws" {
  region = var.region
  default_tags {
    tags = { Project = "Shelf", Environment = var.environment }
  }
}

variable "region" { type = string }
variable "environment" {
  type = string
  validation {
    condition     = contains(["staging", "production"], var.environment)
    error_message = "Select staging or production."
  }
}
variable "hostname" { type = string }
variable "certificate_arn" { type = string }
variable "monthly_budget_usd" {
  type = number
  validation {
    condition     = var.monthly_budget_usd > 0
    error_message = "Enter the approved positive monthly budget in USD."
  }
}
variable "alert_email" { type = string }
variable "github_oidc_provider_arn" { type = string }
variable "github_environment_subject" {
  type        = string
  description = "Exact GitHub OIDC sub claim for the protected environment including immutable owner/repo IDs where applicable."
  validation {
    condition     = can(regex("^repo:[^*]+/[^*]+:environment:(staging|production)$", var.github_environment_subject))
    error_message = "Supply an exact environment subject without wildcard characters."
  }
}
variable "image_digest" {
  type        = string
  default     = null
  description = "First published ECR sha256 digest. Null during registry/network bootstrap."
  validation {
    condition     = var.image_digest == null || can(regex("^sha256:[0-9a-f]{64}$", var.image_digest))
    error_message = "Specify the immutable SHA256 digest."
  }
}
variable "registry_name" {
  type    = string
  default = "shelf"
}
variable "oidc_issuer" { type = string }
variable "oidc_client_id" { type = string }
variable "log_retention_days" {
  type    = number
  default = 14
}
data "aws_caller_identity" "current" {}
data "aws_availability_zones" "available" { state = "available" }
data "aws_partition" "current" {}
locals {
  name           = "shelf-${var.environment}"
  account        = data.aws_caller_identity.current.account_id
  partition      = data.aws_partition.current.partition
  repo_arn       = "arn:${local.partition}:ecr:${var.region}:${local.account}:repository/${var.registry_name}"
  repo_url       = "${local.account}.dkr.ecr.${var.region}.${data.aws_partition.current.dns_suffix}/${var.registry_name}"
  task_resources = var.image_digest == null ? {} : { app = var.image_digest }
}

resource "aws_budgets_budget" "monthly" {
  name         = local.name
  budget_type  = "COST"
  time_unit    = "MONTHLY"
  limit_amount = tostring(var.monthly_budget_usd)
  limit_unit   = "USD"
  # Account-wide actual spend includes untagged charges such as data transfer.
  notification {
    comparison_operator        = "GREATER_THAN"
    threshold                  = 80
    threshold_type             = "PERCENTAGE"
    notification_type          = "ACTUAL"
    subscriber_email_addresses = [var.alert_email]
  }
}

resource "aws_cloudwatch_log_group" "app" {
  name              = "/ecs/${local.name}"
  retention_in_days = var.log_retention_days
}

resource "aws_ecr_repository" "image" {
  count                = var.environment == "staging" ? 1 : 0
  name                 = var.registry_name
  image_tag_mutability = "IMMUTABLE"
  image_scanning_configuration { scan_on_push = true }
}

resource "aws_vpc" "main" {
  cidr_block           = "10.42.0.0/16"
  enable_dns_support   = true
  enable_dns_hostnames = true
  depends_on           = [aws_budgets_budget.monthly, aws_cloudwatch_log_group.app]
}
resource "aws_internet_gateway" "public" { vpc_id = aws_vpc.main.id }
resource "aws_subnet" "public" {
  count             = 2
  vpc_id            = aws_vpc.main.id
  cidr_block        = cidrsubnet(aws_vpc.main.cidr_block, 8, count.index)
  availability_zone = data.aws_availability_zones.available.names[count.index]
}
resource "aws_subnet" "database" {
  count             = 2
  vpc_id            = aws_vpc.main.id
  cidr_block        = cidrsubnet(aws_vpc.main.cidr_block, 8, count.index + 10)
  availability_zone = data.aws_availability_zones.available.names[count.index]
}
resource "aws_route_table" "public" {
  vpc_id = aws_vpc.main.id
  route {
    cidr_block = "0.0.0.0/0"
    gateway_id = aws_internet_gateway.public.id
  }
}
resource "aws_route_table_association" "public" {
  count          = 2
  subnet_id      = aws_subnet.public[count.index].id
  route_table_id = aws_route_table.public.id
}
resource "aws_security_group" "ingress" {
  name   = "${local.name}-ingress"
  vpc_id = aws_vpc.main.id
}
resource "aws_security_group" "task" {
  name   = "${local.name}-task"
  vpc_id = aws_vpc.main.id
}
resource "aws_security_group" "db" {
  name   = "${local.name}-db"
  vpc_id = aws_vpc.main.id
}
resource "aws_vpc_security_group_ingress_rule" "tls" {
  security_group_id = aws_security_group.ingress.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
}
resource "aws_vpc_security_group_egress_rule" "balance" {
  security_group_id            = aws_security_group.ingress.id
  referenced_security_group_id = aws_security_group.task.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
}
resource "aws_vpc_security_group_ingress_rule" "task" {
  security_group_id            = aws_security_group.task.id
  referenced_security_group_id = aws_security_group.ingress.id
  ip_protocol                  = "tcp"
  from_port                    = 8080
  to_port                      = 8080
}
resource "aws_vpc_security_group_egress_rule" "https" {
  security_group_id = aws_security_group.task.id
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
}
resource "aws_vpc_security_group_egress_rule" "pg" {
  security_group_id            = aws_security_group.task.id
  referenced_security_group_id = aws_security_group.db.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}
resource "aws_vpc_security_group_ingress_rule" "pg" {
  security_group_id            = aws_security_group.db.id
  referenced_security_group_id = aws_security_group.task.id
  ip_protocol                  = "tcp"
  from_port                    = 5432
  to_port                      = 5432
}

resource "aws_db_subnet_group" "private" {
  name       = local.name
  subnet_ids = aws_subnet.database[*].id
}
resource "aws_db_instance" "postgres" {
  identifier                  = local.name
  engine                      = "postgres"
  instance_class              = "db.t4g.micro"
  allocated_storage           = 20
  storage_type                = "gp3"
  storage_encrypted           = true
  publicly_accessible         = false
  db_subnet_group_name        = aws_db_subnet_group.private.name
  vpc_security_group_ids      = [aws_security_group.db.id]
  db_name                     = "shelf"
  username                    = "shelf_admin"
  manage_master_user_password = true
  backup_retention_period     = 7
  copy_tags_to_snapshot       = true
  deletion_protection         = true
  skip_final_snapshot         = false
  final_snapshot_identifier   = "${local.name}-final"
}

resource "aws_secretsmanager_secret" "application" {
  name                    = "${local.name}/runtime"
  description             = "Operator-populated JSON: DATABASE_URL and OIDC_CLIENT_SECRET"
  recovery_window_in_days = 7
}
resource "aws_lb" "public" {
  name                       = local.name
  load_balancer_type         = "application"
  security_groups            = [aws_security_group.ingress.id]
  subnets                    = aws_subnet.public[*].id
  drop_invalid_header_fields = true
}
resource "aws_lb_target_group" "service" {
  name        = local.name
  port        = 8080
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = aws_vpc.main.id
  health_check {
    path    = "/health/ready"
    matcher = "200"
  }
}
resource "aws_lb_listener" "https" {
  load_balancer_arn = aws_lb.public.arn
  port              = 443
  protocol          = "HTTPS"
  certificate_arn   = var.certificate_arn
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.service.arn
  }
}

resource "aws_ecs_cluster" "app" { name = local.name }
data "aws_iam_policy_document" "task_trust" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["ecs-tasks.amazonaws.com"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:SourceAccount"
      values   = [local.account]
    }
  }
}
resource "aws_iam_role" "execution" {
  name               = "${local.name}-execution"
  assume_role_policy = data.aws_iam_policy_document.task_trust.json
}
resource "aws_iam_role" "task" {
  name               = "${local.name}-task"
  assume_role_policy = data.aws_iam_policy_document.task_trust.json
}
resource "aws_iam_role_policy" "execution" {
  role = aws_iam_role.execution.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      { Effect = "Allow", Action = "ecr:GetAuthorizationToken", Resource = "*" },
      { Effect = "Allow", Action = ["ecr:BatchCheckLayerAvailability", "ecr:GetDownloadUrlForLayer", "ecr:BatchGetImage"], Resource = local.repo_arn },
      { Effect = "Allow", Action = ["logs:CreateLogStream", "logs:PutLogEvents"], Resource = "${aws_cloudwatch_log_group.app.arn}:*" },
      { Effect = "Allow", Action = "secretsmanager:GetSecretValue", Resource = aws_secretsmanager_secret.application.arn }
    ]
  })
}

resource "aws_ecs_task_definition" "app" {
  for_each                 = local.task_resources
  family                   = local.name
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([{
    name         = "shelf", image = "${local.repo_url}@${each.value}", essential = true, readonlyRootFilesystem = true,
    portMappings = [{ containerPort = 8080, protocol = "tcp" }],
    environment = [
      { name = "PUBLIC_ORIGIN", value = "https://${var.hostname}" },
      { name = "OIDC_ISSUER", value = var.oidc_issuer },
      { name = "OIDC_CLIENT_ID", value = var.oidc_client_id }
    ],
    secrets = [for key in ["DATABASE_URL", "OIDC_CLIENT_SECRET"] : { name = key, valueFrom = "${aws_secretsmanager_secret.application.arn}:${key}::" }],
    logConfiguration = { logDriver = "awslogs", options = {
      "awslogs-region" = var.region, "awslogs-group" = aws_cloudwatch_log_group.app.name, "awslogs-stream-prefix" = "shelf"
    } }
  }])
}
resource "aws_ecs_service" "app" {
  for_each        = local.task_resources
  name            = local.name
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.app[each.key].arn
  launch_type     = "FARGATE"
  # The first deployment runs migrations before it increases desired count.
  desired_count                      = 0
  deployment_minimum_healthy_percent = 100
  deployment_maximum_percent         = 200
  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }
  network_configuration {
    subnets          = aws_subnet.public[*].id
    security_groups  = [aws_security_group.task.id]
    assign_public_ip = true
  }
  load_balancer {
    target_group_arn = aws_lb_target_group.service.arn
    container_name   = "shelf"
    container_port   = 8080
  }
  lifecycle { ignore_changes = [desired_count, task_definition] }
  depends_on = [aws_lb_listener.https]
}
output "registry_url" { value = local.repo_url }
output "database_endpoint" { value = aws_db_instance.postgres.address }
output "runtime_secret_arn" { value = aws_secretsmanager_secret.application.arn }
output "alb_dns_name" { value = aws_lb.public.dns_name }
output "cluster" { value = aws_ecs_cluster.app.name }
output "service" { value = local.name }
output "task_template" { value = try(aws_ecs_task_definition.app["app"].arn, null) }
output "deployment_role_arn" { value = aws_iam_role.github.arn }

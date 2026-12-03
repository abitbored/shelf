# Resolve the latest active revision of a separate, stable maintenance family.
# The command is compatible across revisions; infrastructure owns its pinned image.
resource "aws_ecs_task_definition" "maintenance" {
  for_each                 = local.task_resources
  family                   = "${local.name}-maintenance"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"
  execution_role_arn       = aws_iam_role.execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([{
    name    = "maintenance", image = "${local.repo_url}@${each.value}", command = ["maintenance"], essential = true, readonlyRootFilesystem = true,
    secrets = [{ name = "DATABASE_URL", valueFrom = "${aws_secretsmanager_secret.application.arn}:DATABASE_URL::" }],
    logConfiguration = { logDriver = "awslogs", options = {
      "awslogs-region" = var.region, "awslogs-group" = aws_cloudwatch_log_group.app.name, "awslogs-stream-prefix" = "maintenance"
    } }
  }])
}
resource "aws_scheduler_schedule_group" "maintenance" {
  name = "${local.name}-maintenance"
}
resource "aws_iam_role" "schedule" {
  name = "${local.name}-scheduler"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow", Action = "sts:AssumeRole"
      Principal = { Service = "scheduler.amazonaws.com" }
      Condition = { StringEquals = { "aws:SourceAccount" = local.account }, ArnLike = { "aws:SourceArn" = aws_scheduler_schedule_group.maintenance.arn } }
    }]
  })
}
resource "aws_iam_role_policy" "schedule" {
  for_each = local.task_resources
  role     = aws_iam_role.schedule.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      { Effect = "Allow", Action = "ecs:RunTask", Resource = aws_ecs_task_definition.maintenance[each.key].arn, Condition = { ArnEquals = { "ecs:cluster" = aws_ecs_cluster.app.arn } } },
      { Effect = "Allow", Action = "iam:PassRole", Resource = [aws_iam_role.execution.arn, aws_iam_role.task.arn], Condition = { StringEquals = { "iam:PassedToService" = "ecs-tasks.amazonaws.com" } } }
    ]
  })
}
resource "aws_scheduler_schedule" "maintenance" {
  for_each            = local.task_resources
  name                = local.name
  group_name          = aws_scheduler_schedule_group.maintenance.name
  schedule_expression = "rate(1 day)"
  flexible_time_window { mode = "OFF" }
  target {
    arn      = aws_ecs_cluster.app.arn
    role_arn = aws_iam_role.schedule.arn
    ecs_parameters {
      task_definition_arn = aws_ecs_task_definition.maintenance[each.key].arn
      launch_type         = "FARGATE"
      network_configuration {
        subnets          = aws_subnet.public[*].id
        security_groups  = [aws_security_group.task.id]
        assign_public_ip = true
      }
    }
    retry_policy {
      maximum_event_age_in_seconds = 3600
      maximum_retry_attempts       = 2
    }
  }
  depends_on = [aws_iam_role_policy.schedule]
}

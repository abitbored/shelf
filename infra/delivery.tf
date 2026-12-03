resource "aws_iam_role" "github" {
  name = "${local.name}-deploy"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect    = "Allow", Action = "sts:AssumeRoleWithWebIdentity"
      Principal = { Federated = var.github_oidc_provider_arn }
      Condition = { StringEquals = {
        "token.actions.githubusercontent.com:aud" = "sts.amazonaws.com"
        "token.actions.githubusercontent.com:sub" = var.github_environment_subject
      } }
    }]
  })
  lifecycle {
    precondition {
      condition     = endswith(var.github_environment_subject, ":environment:${var.environment}")
      error_message = "The OIDC subject must match this deployment environment."
    }
  }
}
resource "aws_iam_role_policy" "deploy" {
  role = aws_iam_role.github.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat([
      { Effect = "Allow", Action = ["ecs:DescribeServices", "ecs:UpdateService"], Resource = "arn:${local.partition}:ecs:${var.region}:${local.account}:service/${local.name}/${local.name}" },
      { Effect = "Allow", Action = ["ecs:DescribeTaskDefinition", "ecs:RegisterTaskDefinition"], Resource = "*" },
      { Effect = "Allow", Action = "ecs:RunTask", Resource = "arn:${local.partition}:ecs:${var.region}:${local.account}:task-definition/${local.name}:*", Condition = { ArnEquals = { "ecs:cluster" = aws_ecs_cluster.app.arn } } },
      { Effect = "Allow", Action = "ecs:DescribeTasks", Resource = "arn:${local.partition}:ecs:${var.region}:${local.account}:task/${local.name}/*" },
      { Effect = "Allow", Action = "iam:PassRole", Resource = [aws_iam_role.execution.arn, aws_iam_role.task.arn], Condition = { StringEquals = { "iam:PassedToService" = "ecs-tasks.amazonaws.com" } } }
      ], [for permission in [
        { Effect = "Allow", Action = ["ecr:GetAuthorizationToken"], Resource = "*" },
        { Effect = "Allow", Action = ["ecr:BatchCheckLayerAvailability", "ecr:BatchGetImage", "ecr:CompleteLayerUpload", "ecr:DescribeImages", "ecr:GetDownloadUrlForLayer", "ecr:InitiateLayerUpload", "ecr:PutImage", "ecr:UploadLayerPart"], Resource = local.repo_arn }
    ] : permission if var.environment == "staging"])
  })
}
resource "aws_sns_topic" "alerts" { name = "${local.name}-alerts" }
resource "aws_sns_topic_subscription" "alerts" {
  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}
resource "aws_cloudwatch_metric_alarm" "errors" {
  alarm_name          = "${local.name}-target-5xx"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "HTTPCode_Target_5XX_Count"
  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 2
  threshold           = 0
  comparison_operator = "GreaterThanThreshold"
  dimensions          = { LoadBalancer = aws_lb.public.arn_suffix, TargetGroup = aws_lb_target_group.service.arn_suffix }
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
}
resource "aws_cloudwatch_metric_alarm" "unhealthy" {
  alarm_name          = "${local.name}-unhealthy"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "UnHealthyHostCount"
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 3
  threshold           = 0
  comparison_operator = "GreaterThanThreshold"
  dimensions          = { LoadBalancer = aws_lb.public.arn_suffix, TargetGroup = aws_lb_target_group.service.arn_suffix }
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.alerts.arn]
}
resource "aws_cloudwatch_dashboard" "service" {
  dashboard_name = local.name
  dashboard_body = jsonencode({
    widgets = [for i, chart in [
      { title = "Requests / minute", metric = "RequestCount", stat = "Sum" },
      { title = "Target 5xx / minute", metric = "HTTPCode_Target_5XX_Count", stat = "Sum" },
      { title = "Target response time (p95 seconds)", metric = "TargetResponseTime", stat = "p95" },
      { title = "Unhealthy targets", metric = "UnHealthyHostCount", stat = "Maximum" }
      ] : { type = "metric", x = (i % 2) * 12, y = floor(i / 2) * 6, width = 12, height = 6,
      properties = { title = chart.title, region = var.region, period = 60, stat = chart.stat,
        metrics = [["AWS/ApplicationELB", chart.metric, "LoadBalancer", aws_lb.public.arn_suffix, "TargetGroup", aws_lb_target_group.service.arn_suffix]]
    } }]
  })
}


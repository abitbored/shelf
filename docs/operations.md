# Operating Shelf

## Release gates and evidence

The hosted reference is an AWS deployment for a single region. The project owner selects a region, monthly budget, public hostname with a validated ACM certificate, and managed OIDC client before provisioning. Terraform supports separate staging and production state and uses a shared ECR repository within the same AWS account and region. No AWS resources or provider credentials are required for the local demo.

| Check | Evidence |
| --- | --- |
| Infrastructure syntax and resource schema | Terraform 1.11.4 with AWS provider 5.100.0. `terraform -chdir=infra validate` passed. |
| Bootstrap and first rollout | `terraform -chdir=infra test` passed both offline plans with a mocked AWS account. These test database isolation, retention, a registry-only image bootstrap, and migration-before-traffic settings. |
| Rollout coordinator | `bash infra/test-deploy.sh` invokes the release script with simulated AWS and HTTP responses. Covers success, migration failure, unhealthy smoke checks and ECS automatic rollback. |
| Local logical restore | An independent loopback PostgreSQL 18.6 server was used with the Phase 2 schema. A custom-format dump restored into a fresh database. Verification of the stable user and media IDs, handle, title, status and revision completed in 604 ms including restore time. |
| Local five-minute load rehearsal | One Go process, loopback, local PostgreSQL 18.6, all external providers disabled, ten distinct fixture users with one saved book each. 1,480 library reads and 1,480 searches completed. Library p95 was 22 ms, search p95 was 26 ms, and all 2,960 responses succeeded. Measured against the Phase 2 development binary with SHA256 `ab76048def6a3493b8a288a5afdcdbc1312d4f184edfe6ec20a05b8330afca578`. |
| Hosted measurements | Pending a configured staging environment. Record a live rollback, independent RDS restore, real p95s, redacted dashboard screenshots, and pricing estimate here when exercised. |

## Cost and availability

Start with one 0.25 vCPU / 0.5 GiB Fargate task, one single-AZ `db.t4g.micro` with 20 GiB gp3, seven days of automated RDS backup, and fourteen days of application logs. The ALB spans two availability zones. A single application task or database failure interrupts requests until recovery. Rolling releases permit the old and new tasks to overlap. The staging and production stacks each incur infrastructure charges independently.

Enter the following quantities in the AWS Pricing Calculator for the chosen region. Save the calculator share link, date, traffic assumptions and estimate per environment before applying. Compare the two-environment total with the monthly cap. [AWS Pricing Calculator](https://calculator.aws/)

| Component | Monthly estimate inputs |
| --- | --- |
| ECS and public IPv4 | 730 hours for the task, temporary second task during rollouts, one short maintenance task per day and public IPv4 address-hours |
| ALB and TLS | 730 ALB hours, 730 hours of LCU usage at estimated peak connections and transfer, public IPv4 for each ALB zone, DNS hosted zone/queries if owned |
| PostgreSQL | 730 single-AZ instance hours, 20 GiB gp3, backup above included allocation, optional CPU credits, temporary restore-drill instance |
| Storage and observability | ECR image retention in GiB/month, Secrets Manager secret count and API calls, CloudWatch ingest/storage, alarms and dashboard |
| Network | Internet egress, cross-zone traffic when relevant. Tasks receive public IPs for outbound HTTPS. This design has zero NAT gateway hours. Recalculate gateway hours and bytes if tasks move into private subnets. |

Task ingress accepts 8080 only from the ALB security group. Isolated database subnets have no internet route and accept 5432 only from the task security group. Task egress allows provider and identity HTTPS requests, with application-level endpoint restrictions, and PostgreSQL traffic to RDS. The AWS budget alerts at 80% of the configured account-wide actual spend. A budget sends a notification and does not cap charges. Confirm the SNS email subscription for service alarms. [Fargate networking](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/fargate-task-networking.html)

## Provisioning and first image

1. Create protected GitHub environments `staging` and `production`. Allow deployments from `main`, configure the desired reviewer on production, and obtain the exact repository/environment OIDC subject. Register the shared GitHub identity provider in the AWS account with audience `sts.amazonaws.com`. Each environment's Terraform IAM role requires its exact subject. [GitHub OIDC for AWS](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws)
2. Place infrastructure state in a restricted encrypted backend with locking. Provide an untracked `infra/backend.tf` or an appropriate existing backend configuration for that environment. Use separate backend keys and working directories for staging and production. Review plans before applies. Keep state and saved plans outside Git.
3. Supply `region`, `environment`, `hostname`, `certificate_arn`, `monthly_budget_usd`, `alert_email`, `github_oidc_provider_arn`, `github_environment_subject`, `oidc_issuer` and `oidc_client_id` via a protected variable file or CI inputs. Use a validated certificate in the ALB region. Run `terraform -chdir=infra init`, `terraform -chdir=infra plan`, and apply the reviewed plan. Leave `image_digest` null on first apply. Configure staging first so its immutable ECR repository exists.
4. Point the application hostname at the ALB DNS output. Use the identity provider's confidential server-side client, authorize `https://<hostname>/auth/callback` and require authorization code with PKCE. From a private administration path, use the RDS-managed master secret to create an unprivileged login that owns only the Shelf database/schema and can run its migrations. Keep the master secret out of ECS.
5. Populate the application Secrets Manager secret via the AWS console or an equivalent secret manager. Its JSON keys are `DATABASE_URL` and `OIDC_CLIENT_SECRET`. Use the Shelf database login, RDS DNS name, `sslmode=verify-full` and `sslrootcert=/app/rds-ca-bundle.pem`. The image includes the checksum-pinned AWS trust bundle. For AWS CA rotation, verify the updated bundle against the published AWS trust store, update the Dockerfile checksum, rebuild and deploy before rotating RDS. [AWS RDS trust store](https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem)
6. Set the GitHub environment variables `AWS_ROLE_ARN`, `AWS_REGION`, `ECR_REPO`, `ECS_CLUSTER`, `ECS_SERVICE` and `SMOKE_URL` using the Terraform outputs and the public HTTPS origin. Dispatch **Release** on main with `build_only=true`. Take its digest from the run summary, set `image_digest`, then review and apply the new Terraform plan. The service starts at desired count zero.
7. Dispatch **Release** normally. It runs CI, resolves the immutable ECR image, registers a candidate task definition, runs a locked migration task, checks its exit code, and then starts the application. It checks DB readiness and the HTML shell after ECS stabilization. Select production promotion only for a configured production stack. The production job depends on the successful staging run and receives the identical image digest.
8. Subsequent service releases are owned by the deployment workflow. Terraform owns networking, the task template and daily maintenance. Set Terraform's image digest to the tested release when the maintenance binary or container config changes. After applying an updated task template, set the environment variable `TASK_TEMPLATE` to Terraform's `task_template` output. The release workflow uses its container configuration with the tested digest, and retains the actual current revision for rollback.

Live metadata starts disabled. Never enable a real provider solely by adding a key. First complete its field, asset, retention and export decisions in [the provider policy](provider-policy.md). Keep credentials out of build arguments, Git, logs and screenshots.

## Rollback, backups, and deletion

A migration failure leaves service traffic untouched. A failed rollout or smoke restores the previous task definition and desired count. Schema changes must remain readable and writable by both revisions. Use additive changes, migrate data, deploy compatible readers, then remove retired fields in a later release. The coordinator explicitly checks the running revision to catch an ECS circuit-breaker rollback. Its smoke requests only read state.

For the staging rehearsal, record the old and new image digests, ECS revision ARNs, migration outcome, timestamps, and restore result. Start from a healthy service; induce a failed health check with a staging-only candidate and observe its rollback. Repeat once with desired count two. Verify the previous image serves `/health/ready` and the fixture demo. Redact AWS account, user and session identifiers before publishing evidence.

RDS automated restore points expire after seven days. Keep manual/final snapshots on an explicit seven-day deletion schedule, including restore-drill snapshots. Review inventory after account deletion and before republishing a restored database. Restoring an earlier backup can reintroduce deleted accounts; reconcile deletion records externally or select a recovery point after the deletion before making restored records accessible. Never attach the production service to a drill database.

For a logical rehearsal, set `SHELF_DRILL_DATABASE_URL` to a disposable PostgreSQL admin connection, build the binary with `go build -o shelf .`, and run `node infra/restore-drill.mjs ./shelf` with PostgreSQL client tools on PATH. The script creates uniquely named source and target databases, migrates and seeds the source, restores the dump in a transaction, compares the seeded record and removes the two scratch databases. The timer measures restore plus verification after the empty target has been created.

For a live RDS rehearsal, restore a synthetic staging recovery point to a distinct private instance in the same subnet/security groups. Start a stopwatch at the restore request. Once available, run the same seeded row checks and a readiness probe against the isolated endpoint. Record recovery time, recovery-point age and row verification. Remove the temporary instance and any snapshot it created after recording evidence. A local logical restore measures a different recovery path.

## Performance and portfolio checks

Set `SHELF_LOAD_ORIGIN` to the HTTPS staging origin and `SHELF_LOAD_SESSIONS` to the absolute path of a private JSON array containing ten short-lived synthetic session tokens. Use ten distinct signed-in fixture users with a seeded library entry each. Run `node infra/load.mjs`. Each worker alternates library reads with a “loom” search and waits one second between calls for five minutes. The script reports p95 wall time including response body reads, counts, and failures. The targets are p95 below 300 ms for library and below 2 seconds for search with zero failed requests. Record fixture/live settings, release digest, task count, DB class and network path with the results. Expire the synthetic sessions and delete the token file.

Use the CloudWatch dashboard for request volume, target 5xx, target latency and unhealthy tasks. Start investigations from the response request ID. Inspect service events and recent migrations for readiness failures. For provider failures, check source outcomes and rate-limit activity, then verify a local library edit and repeat the search. Avoid recording queries, review bodies, cookies or secrets.

In CloudWatch Logs Insights, use `filter msg = "provider_response" | stats count(*) by bin(5m), provider, status` to count upstream 429 and 5xx responses. Use `filter msg = "http_request" | stats max(100 * db_acquired / db_max) as peak_pool_percent by bin(5m)` to inspect database pool saturation.

Run the five-person study from the specification after the signed-in flow is stable. Record independent completion and median time to save a known title. Capture a short synthetic-only walkthrough covering four saved types, provider degradation with library edits, and a staging rollback. Link the live demo, redacted dashboard, calculator estimate and recovery measurements from the project README once those artifacts exist.

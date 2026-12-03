#!/usr/bin/env bash
# Runs on the GitHub-hosted Linux runner. Credentials come from the environment's OIDC role.
set -euo pipefail
: "${ECS_CLUSTER:?}" "${ECS_SERVICE:?}" "${IMAGE:?}" "${SMOKE_URL:?}"
[[ "$IMAGE" =~ @sha256:[0-9a-f]{64}$ ]] || { echo "Immutable image digest required" >&2; exit 2; }
work=$(mktemp -d)
trap 'rm -f "$work"/{service,task,candidate,overrides,network,run}.json; rmdir "$work"' EXIT
ecs=(aws ecs --no-cli-pager)
"${ecs[@]}" describe-services --cluster "$ECS_CLUSTER" --services "$ECS_SERVICE" > "$work/service.json"
previous=$(jq -er '.services[0].taskDefinition' "$work/service.json")
previous_count=$(jq -er '.services[0].desiredCount' "$work/service.json")
jq -e '.services[0].networkConfiguration' "$work/service.json" > "$work/network.json"
"${ecs[@]}" describe-task-definition --task-definition "${TASK_TEMPLATE:-$previous}" > "$work/task.json"
jq -e --arg image "$IMAGE" '.taskDefinition
  | del(.taskDefinitionArn,.revision,.status,.requiresAttributes,.compatibilities,.registeredAt,.registeredBy,.deregisteredAt)
  | if ([.containerDefinitions[]|select(.name=="shelf")]|length) != 1 then error("expected shelf container") else . end
  | (.containerDefinitions[] | select(.name=="shelf").image) = $image' "$work/task.json" > "$work/candidate.json"
candidate=$("${ecs[@]}" register-task-definition --cli-input-json "file://$work/candidate.json" --query taskDefinition.taskDefinitionArn --output text)
jq -n '{containerOverrides:[{name:"shelf",command:["migrate"]}]}' > "$work/overrides.json"
"${ecs[@]}" run-task --cluster "$ECS_CLUSTER" --launch-type FARGATE --task-definition "$candidate" \
  --network-configuration "file://$work/network.json" --overrides "file://$work/overrides.json" > "$work/run.json"
migration=$(jq -er 'if (.failures|length)>0 then error("migration could not start") else .tasks[0].taskArn end' "$work/run.json")
"${ecs[@]}" wait tasks-stopped --cluster "$ECS_CLUSTER" --tasks "$migration"
"${ecs[@]}" describe-tasks --cluster "$ECS_CLUSTER" --tasks "$migration" |
  jq -e '.tasks[0].containers[] | select(.name=="shelf") | .exitCode == 0' >/dev/null

rollback() {
  echo "Restoring $previous at desired count $previous_count" >&2
  "${ecs[@]}" update-service --cluster "$ECS_CLUSTER" --service "$ECS_SERVICE" --task-definition "$previous" --desired-count "$previous_count" >/dev/null
  "${ecs[@]}" wait services-stable --cluster "$ECS_CLUSTER" --services "$ECS_SERVICE"
}
smoke() {
  # services-stable can also succeed after ECS has rolled back the failed deployment.
  "${ecs[@]}" describe-services --cluster "$ECS_CLUSTER" --services "$ECS_SERVICE" |
    jq -e --arg candidate "$candidate" '.services[0].taskDefinition == $candidate' >/dev/null || return 1
  curl --fail --show-error --silent --max-time 15 --retry 3 "${SMOKE_URL%/}/health/ready" >/dev/null || return 1
  curl --fail --show-error --silent --max-time 15 "${SMOKE_URL%/}/" | grep -qi '<!doctype html' || return 1
}
desired=$(( previous_count > 0 ? previous_count : 1 ))
if ! "${ecs[@]}" update-service --cluster "$ECS_CLUSTER" --service "$ECS_SERVICE" --task-definition "$candidate" --desired-count "$desired" >/dev/null ||
   ! "${ecs[@]}" wait services-stable --cluster "$ECS_CLUSTER" --services "$ECS_SERVICE" ||
   ! smoke; then
  rollback
  exit 1
fi
printf 'Released %s\nPrevious %s\nCurrent %s\n' "$IMAGE" "$previous" "$candidate"

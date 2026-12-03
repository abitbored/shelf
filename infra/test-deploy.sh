#!/usr/bin/env bash
# Offline rehearsal for the rollout coordinator. Only the AWS/curl boundaries are replaced.
set -euo pipefail
sandbox=$(mktemp -d)
trap 'rm -f "$sandbox"/{aws,curl,deployed,updates}; rmdir "$sandbox"' EXIT
export REHEARSAL_DIR=$sandbox
cat > "$sandbox/aws" <<'MOCK'
#!/usr/bin/env bash
set -euo pipefail
[[ "$1" == ecs && "$2" == --no-cli-pager ]]
shift 2
case "$1" in
  describe-services)
    current=previous
    if [[ -s "$REHEARSAL_DIR/deployed" ]]; then current=$(cat "$REHEARSAL_DIR/deployed"); fi
    if [[ "$SCENARIO" == circuit ]]; then current=previous; fi
    printf '{"services":[{"taskDefinition":"%s","desiredCount":1,"networkConfiguration":{"awsvpcConfiguration":{"subnets":["synthetic"]}}}]}\n' "$current"
    ;;
  describe-task-definition)
    echo '{"taskDefinition":{"taskDefinitionArn":"previous","family":"shelf-staging","revision":1,"containerDefinitions":[{"name":"shelf","image":"old"}]}}'
    ;;
  register-task-definition)
    jq -e --arg image "$IMAGE" '(.containerDefinitions[0].image == $image) and (has("revision")|not)' "${3#file://}" >/dev/null
    echo candidate
    ;;
  run-task)
    echo '{"failures":[],"tasks":[{"taskArn":"one-off-migration"}]}'
    ;;
  describe-tasks)
    code=0
    if [[ "$SCENARIO" == migration ]]; then code=1; fi
    printf '{"tasks":[{"containers":[{"name":"shelf","exitCode":%s}]}]}\n' "$code"
    ;;
  wait) exit 0 ;;
  update-service)
    shift
    while [[ $# -gt 0 ]]; do
      if [[ "$1" == --task-definition ]]; then
        echo "$2" > "$REHEARSAL_DIR/deployed"
        echo "$2" >> "$REHEARSAL_DIR/updates"
        exit 0
      fi
      shift
    done
    exit 1 ;;
  *) exit 1 ;;
esac
MOCK
cat > "$sandbox/curl" <<'MOCK'
#!/usr/bin/env bash
set -eu
if [[ "$SCENARIO" == unhealthy ]]; then exit 22; fi
echo '<!doctype html><title>Synthetic</title>'
MOCK
chmod +x "$sandbox/aws" "$sandbox/curl"
export PATH="$sandbox:$PATH"
export ECS_CLUSTER=synthetic ECS_SERVICE=synthetic SMOKE_URL=https://example.invalid
export IMAGE="synthetic@sha256:$(printf '%064d' 0)"
for SCENARIO in healthy migration unhealthy circuit; do
  export SCENARIO
  : > "$sandbox/deployed"
  : > "$sandbox/updates"
  failed=0
  bash infra/deploy.sh || failed=1
  actual=$(paste -sd, "$sandbox/updates")
  case "$SCENARIO" in
    healthy) [[ "$failed:$actual" == '0:candidate' ]] ;;
    migration) [[ "$failed:$actual" == '1:' ]] ;;
    unhealthy|circuit) [[ "$failed:$actual" == '1:candidate,previous' ]] ;;
  esac
  echo "$SCENARIO passed"
done

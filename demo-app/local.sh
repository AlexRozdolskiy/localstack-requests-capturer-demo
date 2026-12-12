#!/bin/bash
set -euo pipefail

export AWS_ACCESS_KEY_ID="${AWS_ACCESS_KEY_ID:-test}"
export AWS_SECRET_ACCESS_KEY="${AWS_SECRET_ACCESS_KEY:-test}"
export AWS_DEFAULT_REGION="${AWS_DEFAULT_REGION:-us-east-1}"

endpoint="${AWS_ENDPOINT:-http://localstack:4566}"

for _ in $(seq 1 45); do
  if bash -c 'echo >/dev/tcp/localstack/4566' 2>/dev/null; then
    break
  fi
  sleep 2
done

aws --endpoint-url="$endpoint" s3 ls
aws --endpoint-url="$endpoint" sqs list-queues
aws --endpoint-url="$endpoint" kinesis list-streams
aws --endpoint-url="$endpoint" lambda list-functions

sleep 360000

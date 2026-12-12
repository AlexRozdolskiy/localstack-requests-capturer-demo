#!/bin/bash
set -euo pipefail

helm repo add localstack https://localstack.github.io/helm-charts --force-update
helm repo update localstack
helm upgrade --install localstack localstack/localstack --values deploy/localstack-values.yaml

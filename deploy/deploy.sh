#!/bin/bash
set -euo pipefail

kubectl apply -f deploy/rbac.yaml
kubectl delete deploy demo --ignore-not-found
kubectl apply -f deploy/deploy.yaml

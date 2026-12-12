#!/bin/bash
set -euo pipefail

kubectl logs -l app=demo -c capturer

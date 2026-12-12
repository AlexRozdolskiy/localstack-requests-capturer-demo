#!/bin/bash
set -euo pipefail

docker build . -f build/capturer.Dockerfile -t capturer
docker tag capturer localhost:5001/capturer
docker push localhost:5001/capturer

docker build . -f demo-app/s3.Dockerfile -t demo
docker tag demo localhost:5001/demo
docker push localhost:5001/demo

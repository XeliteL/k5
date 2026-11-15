#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../docs/diagrams"
docker run --rm -u "$(id -u):$(id -g)" -v "$PWD:/data" -w /data plantuml/plantuml:latest \
  -tpng -charset UTF-8 -failfast2 *.puml
ls -1 *.png

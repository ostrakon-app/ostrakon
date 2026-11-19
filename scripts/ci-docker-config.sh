#!/usr/bin/env bash
# Give the job its own Docker client config (docs/ci.md).
#
#   scripts/ci-docker-config.sh <dir>
#
# Two runner instances share one OS user, so one ~/.docker/config.json. Without this
# the registry login of one job and the logout that docker/login-action runs when a
# job ends step on the other job's credentials. Writes DOCKER_CONFIG=<dir> to
# $GITHUB_ENV, so run it before docker/login-action. Client plugins (buildx) from the
# user's config are linked in, since DOCKER_CONFIG also moves the plugin lookup.
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "usage: $0 <dir>" >&2
  exit 2
fi

dir=$1
mkdir -p "$dir"
if [ -d "${HOME}/.docker/cli-plugins" ]; then
  rm -rf "${dir}/cli-plugins"
  ln -s "${HOME}/.docker/cli-plugins" "${dir}/cli-plugins"
fi

DOCKER_CONFIG=$dir docker buildx version >/dev/null \
  || { echo "::error::docker buildx is not available with DOCKER_CONFIG=${dir}"; exit 1; }

echo "DOCKER_CONFIG=${dir}" >> "${GITHUB_ENV}"
echo "docker config: ${dir}"

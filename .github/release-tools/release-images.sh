#!/usr/bin/env bash
set -euo pipefail
: "${RELEASE_VERSION:?}" "${RELEASE_SHA:?}" "${GITHUB_REPOSITORY:?}" "${RUNNER_TEMP:?}"
owner=${GITHUB_REPOSITORY%%/*}
image_version=${RELEASE_IMAGE_VERSION:-$RELEASE_VERSION}
registries=("ghcr.io/${owner,,}/sub2api")
if [[ ${SIMPLE_RELEASE:-false} != true && ${DOCKERHUB_USERNAME:-skip} != skip ]]; then
  registries+=("${DOCKERHUB_USERNAME}/sub2api")
fi
arches=(amd64 arm64)
if [[ ${SIMPLE_RELEASE:-false} == true ]]; then arches=(amd64); fi
image_digest() {
  LC_ALL=C docker buildx imagetools inspect "$1" | awk '$1 == "Digest:" && !printed { print $2; printed = 1 }'
}
fork_release=false
if [[ $image_version == v*-mr-* ]]; then
  fork_release=true
  if [[ ${SIMPLE_RELEASE:-false} == true ]]; then
    echo 'MagicRealms releases require both registries and both architectures' >&2
    exit 1
  fi
  if [[ ${DRY_RUN:-false} != true ]]; then
    if [[ ${#registries[@]} != 2 ]]; then
      echo 'MagicRealms releases require Docker Hub credentials' >&2
      exit 1
    fi
    for registry in "${registries[@]}"; do
      for tag in "$image_version" "$image_version-amd64" "$image_version-arm64"; do
        if result=$(docker buildx imagetools inspect "$registry:$tag" 2>&1); then
          printf 'Image tag already exists: %s:%s\n' "$registry" "$tag" >&2
          exit 1
        fi
        if ! grep -Eqi 'manifest unknown|(^|[ :])not found$' <<< "$result"; then
          printf 'Could not verify tag availability: %s\n' "$result" >&2
          exit 1
        fi
      done
    done
  fi
fi
for arch in "${arches[@]}"; do
  args=(--platform "linux/$arch" --file ".release-context/$arch/Dockerfile"
    --label "org.opencontainers.image.version=$image_version"
    --label "org.opencontainers.image.revision=$RELEASE_SHA"
    --label "org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY")
  for registry in "${registries[@]}"; do
    args+=(--tag "$registry:$image_version-$arch")
    if [[ ${SIMPLE_RELEASE:-false} == true ]]; then
      args+=(--tag "$registry:$image_version" --tag "$registry:latest")
    fi
  done
  if [[ ${DRY_RUN:-false} == true ]]; then
    args+=(--output "type=oci,dest=$RUNNER_TEMP/sub2api-$arch.oci.tar")
  else
    args+=(--push)
  fi
  docker buildx build "${args[@]}" ".release-context/$arch"
done
if [[ ${DRY_RUN:-false} != true && ${SIMPLE_RELEASE:-false} != true ]]; then
  if [[ $fork_release == true ]]; then
    digests=()
    for registry in "${registries[@]}"; do
      docker buildx imagetools create --tag "$registry:$image_version" \
        "$registry:$image_version-amd64" "$registry:$image_version-arm64"
      digest=$(image_digest "$registry:$image_version")
      if [[ ! $digest =~ ^sha256:[a-f0-9]{64}$ ]]; then
        printf 'Could not verify manifest digest for %s:%s\n' "$registry" "$image_version" >&2
        exit 1
      fi
      printf '%s:%s %s\n' "$registry" "$image_version" "$digest"
      digests+=("$digest")
    done
    if [[ ${digests[0]} != "${digests[1]}" ]]; then
      echo 'The two version manifests differ; refusing to update latest' >&2
      exit 1
    fi
    for registry in "${registries[@]}"; do
      docker buildx imagetools create --tag "$registry:latest" "$registry@${digests[0]}"
      [[ $(image_digest "$registry:latest") == "${digests[0]}" ]]
    done
    exit 0
  fi
  major=${RELEASE_VERSION%%.*}
  minor=${RELEASE_VERSION#*.}; minor=${minor%%.*}
  for registry in "${registries[@]}"; do
    docker buildx imagetools create \
      --tag "$registry:$RELEASE_VERSION" --tag "$registry:latest" \
      --tag "$registry:$major.$minor" --tag "$registry:$major" \
      "$registry:$RELEASE_VERSION-amd64" "$registry:$RELEASE_VERSION-arm64"
  done
fi

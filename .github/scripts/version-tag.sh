#!/usr/bin/env bash
set -eo pipefail

version=$(cat VERSION)
semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
if [[ ! "$version" =~ $semver ]]; then
  echo "::error::VERSION must contain a SemVer version without a v prefix"
  exit 1
fi
prerelease=${version%%+*}
if [[ "$prerelease" == *-* ]]; then
  prerelease=${prerelease#*-}
  IFS=. read -r -a identifiers <<< "$prerelease"
  for identifier in "${identifiers[@]}"; do
    if [[ "$identifier" =~ ^0[0-9]+$ ]]; then
      echo "::error::Numeric prerelease identifiers must not contain leading zeroes"
      exit 1
    fi
  done
fi
tag="v$version"
if git ls-remote --exit-code --refs origin "refs/tags/$tag" >/dev/null; then
  echo "Tag $tag already exists; leaving it unchanged."
  exit 0
else
  status=$?
  if [[ "$status" -ne 2 ]]; then
    echo "::error::Could not check remote tags"
    exit "$status"
  fi
fi
git config user.name "github-actions[bot]"
git config user.email "github-actions[bot]@users.noreply.github.com"
git tag "$tag" "$GITHUB_SHA"
if git push origin "refs/tags/$tag"; then
  echo "Published $tag at $GITHUB_SHA"
else
  status=$?
  if git ls-remote --exit-code --refs origin "refs/tags/$tag" >/dev/null; then
    echo "Tag $tag appeared on the remote; leaving it unchanged."
  else
    echo "::error::Could not publish $tag"
    exit "$status"
  fi
fi

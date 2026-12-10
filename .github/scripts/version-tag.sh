#!/usr/bin/env bash
set -eo pipefail

version=$(cat VERSION)
semver='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$'
if [[ ! "$version" =~ $semver ]]; then
  echo "::error::VERSION must contain a SemVer version without a v prefix"
  exit 1
fi
if [[ "$version" == *+* ]]; then
  echo "::error::VERSION must not contain build metadata for Go module tags"
  exit 1
fi
major=${version%%.*}
if [[ "$major" != 0 && "$major" != 1 ]]; then
  echo "::error::Major versions 2 and above require versioned module paths"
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

remote_tag_commit() {
  local ref=$1 output status sha name commit="" peeled=""
  if output=$(git ls-remote --exit-code origin "$ref" "$ref^{}"); then
    while IFS=$'\t' read -r sha name; do
      if [[ "$name" == "$ref" ]]; then
        commit=$sha
      elif [[ "$name" == "$ref^{}" ]]; then
        peeled=$sha
      fi
    done <<< "$output"
    printf '%s\n' "${peeled:-$commit}"
  else
    status=$?
    return "$status"
  fi
}

if existing=$(remote_tag_commit "refs/tags/$tag"); then
  if [[ "$existing" != "$GITHUB_SHA" ]]; then
    echo "Tag $tag already exists; leaving it and its module tags unchanged."
    exit 0
  fi
else
  status=$?
  if [[ "$status" -ne 2 ]]; then
    echo "::error::Could not check remote tag $tag"
    exit "$status"
  fi
fi

tags=("$tag")
mapfile -t module_files < <(git ls-files -- '*go.mod')
for file in "${module_files[@]}"; do
  case "$file" in
    examples/*) continue ;;
    */go.mod) module_dir=${file%/go.mod} ;;
    *) continue ;;
  esac
  module_path=$(awk '$1 == "module" { print $2; exit }' "$file")
  if [[ "$module_path" != "github.com/go-mice/mice-framework/$module_dir" ]]; then
    echo "::error::$file has an unexpected module path: $module_path"
    exit 1
  fi
  core_version=$(awk '
    $1 == "require" && $2 == "github.com/go-mice/mice-framework/core" { print $3; exit }
    $1 == "github.com/go-mice/mice-framework/core" { print $2; exit }
  ' "$file")
  if [[ -n "$core_version" && "$core_version" != "$tag" ]]; then
    echo "::error::$file requires core $core_version; expected $tag"
    exit 1
  fi
  tags+=("$module_dir/$tag")
done

refs=()
for module_tag in "${tags[@]}"; do
  ref="refs/tags/$module_tag"
  if existing=$(remote_tag_commit "$ref"); then
    if [[ "$existing" != "$GITHUB_SHA" ]]; then
      echo "::error::Tag $module_tag already points to a different commit"
      exit 1
    fi
    continue
  else
    status=$?
    if [[ "$status" -ne 2 ]]; then
      echo "::error::Could not check remote tag $module_tag"
      exit "$status"
    fi
  fi
  if git show-ref --verify --quiet "$ref"; then
    if [[ "$(git rev-parse "$ref^{commit}")" != "$GITHUB_SHA" ]]; then
      echo "::error::Local tag $module_tag already points to a different commit"
      exit 1
    fi
  else
    git tag "$module_tag" "$GITHUB_SHA"
  fi
  refs+=("$ref")
done

if [[ ${#refs[@]} -eq 0 ]]; then
  echo "All tags for $tag already exist."
  exit 0
fi

if git push --atomic origin "${refs[@]}"; then
  echo "Published ${#refs[@]} tags for $tag at $GITHUB_SHA"
else
  status=$?
  echo "::error::Could not publish tags for $tag"
  exit "$status"
fi

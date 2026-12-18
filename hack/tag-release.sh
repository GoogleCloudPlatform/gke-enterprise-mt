#!/usr/bin/env bash

# Copyright 2026 The Kubernetes Authors.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

set -o errexit
set -o nounset
set -o pipefail

# Computes and creates the next Git-tag-driven v1.<k8s-minor>.<patch> tag on a
# release-1.<k8s-minor> branch (with a transitional fallback on main only while
# go.mod tracks k8s.io/client-go v0.37.*).

REPO_ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "${REPO_ROOT}"

usage() {
  cat <<'EOF'
Usage: hack/tag-release.sh [options]

Options:
  --branch <name>        Branch being tagged (defaults to current git branch)
  --remote <name>        Git remote to fetch/push tags (default: origin)
  --allow-main-fallback  Allow transitional v1.37.x tagging on main while go.mod is v0.37.*
  --create-release       Create a GitHub Release via gh CLI after pushing the tag
  --no-fetch             Skip git fetch (useful for local offline testing)
  -y, --yes              Non-interactive mode: create and push tag without prompting
  -d, --dry-run          Print the calculated tag without creating or pushing it
  -h, --help             Show this help message
EOF
}

BRANCH=""
REMOTE="origin"
ALLOW_MAIN_FALLBACK=false
CREATE_RELEASE=false
NO_FETCH=false
YES_MODE=false
DRY_RUN=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --branch)
      BRANCH="$2"
      shift 2
      ;;
    --remote)
      REMOTE="$2"
      shift 2
      ;;
    --allow-main-fallback)
      ALLOW_MAIN_FALLBACK=true
      shift
      ;;
    --create-release)
      CREATE_RELEASE=true
      shift
      ;;
    --no-fetch)
      NO_FETCH=true
      shift
      ;;
    -y|--yes)
      YES_MODE=true
      shift
      ;;
    -d|--dry-run)
      DRY_RUN=true
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ERROR: Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ ! -f "go.mod" ]]; then
  echo "ERROR: go.mod not found in ${REPO_ROOT}" >&2
  exit 1
fi

if [[ -z "${BRANCH}" ]]; then
  BRANCH=$(git rev-parse --abbrev-ref HEAD)
fi

extract_k8s_minor() {
  local mod="$1"
  local ver
  ver=$(awk -v m="$mod" '$1 == m {print $2; exit}' go.mod)
  if [[ ! "${ver}" =~ ^v0\.([0-9]+)\.[0-9]+ ]]; then
    echo "ERROR: Could not parse v0.<minor>.<patch> version for ${mod} in go.mod (found: '${ver}')" >&2
    exit 1
  fi
  echo "${BASH_REMATCH[1]}"
}

CLIENT_GO_MINOR=$(extract_k8s_minor "k8s.io/client-go")
API_MINOR=$(extract_k8s_minor "k8s.io/api")
APIMACHINERY_MINOR=$(extract_k8s_minor "k8s.io/apimachinery")

if [[ "${CLIENT_GO_MINOR}" != "${API_MINOR}" || "${CLIENT_GO_MINOR}" != "${APIMACHINERY_MINOR}" ]]; then
  echo "ERROR: Mismatched k8s.io minors in go.mod: client-go=0.${CLIENT_GO_MINOR}, api=0.${API_MINOR}, apimachinery=0.${APIMACHINERY_MINOR}" >&2
  exit 1
fi

TARGET_MINOR=""
if [[ "${BRANCH}" =~ ^release-1\.([0-9]+)$ ]]; then
  BRANCH_MINOR="${BASH_REMATCH[1]}"
  if [[ "${BRANCH_MINOR}" != "${CLIENT_GO_MINOR}" ]]; then
    echo "ERROR: Branch ${BRANCH} expects k8s.io/client-go v0.${BRANCH_MINOR}.*, but go.mod has v0.${CLIENT_GO_MINOR}.*" >&2
    exit 1
  fi
  TARGET_MINOR="${BRANCH_MINOR}"
elif [[ "${BRANCH}" == "main" && "${ALLOW_MAIN_FALLBACK}" == "true" && "${CLIENT_GO_MINOR}" == "37" ]]; then
  echo "Transitional fallback: tagging v1.37.x on main while go.mod is on v0.37.*."
  TARGET_MINOR="37"
else
  echo "ERROR: Refusing to cut release tag on branch '${BRANCH}' (go.mod k8s.io/client-go v0.${CLIENT_GO_MINOR}.*). Tags must be cut from release-1.${CLIENT_GO_MINOR}." >&2
  exit 1
fi

if [[ "${NO_FETCH}" == "false" ]]; then
  echo "Fetching tags from ${REMOTE}..."
  git fetch "${REMOTE}" --tags --force
fi

HEAD_SHA=$(git rev-parse HEAD)
EXISTING_HEAD_TAG=$(git tag --points-at "${HEAD_SHA}" -l "v1.${TARGET_MINOR}.*" | grep -E "^v1\.${TARGET_MINOR}\.[0-9]+$" | head -n 1 || true)
if [[ -n "${EXISTING_HEAD_TAG}" ]]; then
  echo "HEAD (${HEAD_SHA:0:8}) is already tagged as ${EXISTING_HEAD_TAG}. Skipping."
  exit 0
fi

LATEST_GLOBAL_TAG=$(git tag -l "v1.${TARGET_MINOR}.*" --sort=-v:refname | grep -E "^v1\.${TARGET_MINOR}\.[0-9]+$" | head -n 1 || true)
LATEST_MERGED_TAG=$(git tag -l "v1.${TARGET_MINOR}.*" --merged "${HEAD_SHA}" --sort=-v:refname | grep -E "^v1\.${TARGET_MINOR}\.[0-9]+$" | head -n 1 || true)

has_release_relevant_changes() {
  local files="$1"
  local file
  while IFS= read -r file; do
    [[ -z "${file}" ]] && continue
    if [[ "${file}" == "pkg/VERSION" ]]; then
      continue
    fi
    if [[ "${file}" =~ ^(pkg/|cmd/|go\.mod$|go\.sum$|vendor/) ]]; then
      return 0
    fi
  done <<< "${files}"
  return 1
}

NEXT_TAG=""
if [[ -z "${LATEST_GLOBAL_TAG}" ]]; then
  NEXT_TAG="v1.${TARGET_MINOR}.0"
  echo "No existing v1.${TARGET_MINOR}.* tags found. Initial release tag: ${NEXT_TAG}"
else
  if [[ -n "${LATEST_MERGED_TAG}" ]]; then
    CHANGED_FILES=$(git diff --name-only "${LATEST_MERGED_TAG}..${HEAD_SHA}")
    if ! has_release_relevant_changes "${CHANGED_FILES}"; then
      echo "No release-relevant code or dependency changes since ${LATEST_MERGED_TAG}. Skipping tag."
      exit 0
    fi
  else
    CHANGED_FILES=$(git diff-tree --no-commit-id --name-only -r "${HEAD_SHA}")
    if ! has_release_relevant_changes "${CHANGED_FILES}"; then
      echo "No release-relevant code or dependency changes in ${HEAD_SHA:0:8}. Skipping tag."
      exit 0
    fi
  fi

  LATEST_PATCH="${LATEST_GLOBAL_TAG##*.}"
  NEXT_PATCH=$((LATEST_PATCH + 1))
  NEXT_TAG="v1.${TARGET_MINOR}.${NEXT_PATCH}"
  echo "Latest v1.${TARGET_MINOR}.* tag: ${LATEST_GLOBAL_TAG} -> next tag: ${NEXT_TAG}"
fi

if git rev-parse "refs/tags/${NEXT_TAG}" >/dev/null 2>&1; then
  echo "ERROR: Tag ${NEXT_TAG} already exists." >&2
  exit 1
fi

if [[ "${DRY_RUN}" == "true" ]]; then
  echo "DRY RUN: would create and push tag ${NEXT_TAG} on ${BRANCH} (${HEAD_SHA:0:8})"
  exit 0
fi

if [[ "${YES_MODE}" == "false" ]]; then
  read -r -p "Create and push tag ${NEXT_TAG} on ${BRANCH} (${HEAD_SHA:0:8})? (y/N): " CONFIRM
  if [[ ! "${CONFIRM}" =~ ^[Yy]$ ]]; then
    echo "Aborted."
    exit 0
  fi
fi

echo "Creating annotated tag ${NEXT_TAG} at ${HEAD_SHA:0:8}..."
git tag -a "${NEXT_TAG}" -m "Release ${NEXT_TAG}" "${HEAD_SHA}"
git push "${REMOTE}" "refs/tags/${NEXT_TAG}"

if [[ "${CREATE_RELEASE}" == "true" ]]; then
  if command -v gh >/dev/null 2>&1; then
    HIGHEST_MINOR=$(git tag -l "v1.*" | sed -nE 's/^v1\.([0-9]+)\.[0-9]+$/\1/p' | sort -n | tail -n 1 || echo "${TARGET_MINOR}")
    LATEST_FLAG="--latest=true"
    if [[ "${TARGET_MINOR}" -lt "${HIGHEST_MINOR}" ]]; then
      LATEST_FLAG="--latest=false"
    fi
    echo "Creating GitHub Release ${NEXT_TAG} (${LATEST_FLAG})..."
    gh release create "${NEXT_TAG}" \
      --target "${BRANCH}" \
      --title "${NEXT_TAG}" \
      --generate-notes \
      "${LATEST_FLAG}" || echo "Warning: gh release create failed for ${NEXT_TAG} (tag was already pushed)."
  else
    echo "Warning: gh CLI not found; skipping GitHub Release creation."
  fi
fi

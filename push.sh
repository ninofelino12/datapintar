#!/bin/bash
# Push ke GitHub: add, commit, push

set -e

BRANCH="main"
COMMIT_MSG="${1:-update}"

echo "Menambahkan perubahan..."
git add -A

echo "Membuat commit: $COMMIT_MSG"
git commit -m "$COMMIT_MSG"

echo "Push ke origin/$BRANCH..."
git push origin "$BRANCH"

echo "Selesai!"

#!/bin/sh
set -e

if [ -n "$UMAMI_SRC" ] && [ -n "$UMAMI_ID" ]; then
  SCRIPT_TAG="<script defer src=\"${UMAMI_SRC}/script.js\" data-website-id=\"${UMAMI_ID}\" data-performance=\"true\"></script>"
  find /srv -name '*.html' -exec sed -i \
    -e "s|<!-- __UMAMI_PLACEHOLDER__ -->|${SCRIPT_TAG}|g" {} +
else
  find /srv -name '*.html' -exec sed -i '/<!-- __UMAMI_PLACEHOLDER__ -->/d' {} +
fi

exec "$@"

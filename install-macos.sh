#!/bin/zsh
set -euo pipefail

SCRIPT_DIR="${0:A:h}"
CONNECTOR_ID="twenty"

if ! command -v openboard >/dev/null 2>&1; then
  echo "OpenBoard is not installed or 'openboard' is not on PATH."
  echo "Install OpenBoard first, then run this script again."
  exit 1
fi

read -r "TWENTY_URL?Twenty URL: "
if [[ -z "$TWENTY_URL" ]]; then echo "Twenty URL is required."; exit 1; fi
read -r -s "TWENTY_API_KEY?Twenty API key: "
echo

openboard connector add "$SCRIPT_DIR" --yes
openboard connector set "$CONNECTOR_ID" endpoint "$TWENTY_URL"
printf '%s' "$TWENTY_API_KEY" | openboard connector set "$CONNECTOR_ID" api_key -
openboard connector enable "$CONNECTOR_ID"
openboard connector run "$CONNECTOR_ID"

echo "Twenty/OpenBoard connector installed and configured."

#!/bin/zsh
set -euo pipefail

SCRIPT_DIR="${0:A:h}"
CONNECTOR_ID="twenty"

if [[ ! -f "$SCRIPT_DIR/connector.json" ]]; then
  TEMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$TEMP_DIR"' EXIT
  curl -fsSL "https://github.com/JaanusM/twenty-openboard/archive/refs/heads/main.zip" -o "$TEMP_DIR/twenty-openboard.zip"
  unzip -q "$TEMP_DIR/twenty-openboard.zip" -d "$TEMP_DIR"
  SCRIPT_DIR="$TEMP_DIR/twenty-openboard-main"
fi

if command -v openboard >/dev/null 2>&1; then
  OPENBOARD_BIN="$(command -v openboard)"
elif [[ -f "/Applications/OpenBoard.app/Contents/MacOS/openboard" ]]; then
  OPENBOARD_BIN="/Applications/OpenBoard.app/Contents/MacOS/openboard"
elif [[ -f "/Applications/OpenBoard.app/Contents/MacOS/OpenBoard" ]]; then
  OPENBOARD_BIN="/Applications/OpenBoard.app/Contents/MacOS/OpenBoard"
else
  OPENBOARD_BIN="$(find /Applications "$HOME/Applications" -type f \( -name openboard -o -name OpenBoard \) -print -quit 2>/dev/null || true)"
  if [[ -n "$OPENBOARD_BIN" ]]; then
    :
  else
  echo "OpenBoard is not installed or 'openboard' is not on PATH."
  echo "Install OpenBoard first, or make its CLI available as 'openboard', then run this script again."
  exit 1
  fi
fi

read -r "TWENTY_URL?Twenty URL: " </dev/tty
if [[ -z "$TWENTY_URL" ]]; then echo "Twenty URL is required."; exit 1; fi
read -r -s "TWENTY_API_KEY?Twenty API key: " </dev/tty
echo

"$OPENBOARD_BIN" connector add "$SCRIPT_DIR" --yes
"$OPENBOARD_BIN" connector set "$CONNECTOR_ID" endpoint "$TWENTY_URL"
printf '%s' "$TWENTY_API_KEY" | "$OPENBOARD_BIN" connector set "$CONNECTOR_ID" api_key -
"$OPENBOARD_BIN" connector enable "$CONNECTOR_ID"
"$OPENBOARD_BIN" connector run "$CONNECTOR_ID"

echo "Twenty/OpenBoard connector installed and configured."

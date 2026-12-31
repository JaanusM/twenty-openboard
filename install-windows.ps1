$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ConnectorId = "twenty"

if (-not (Get-Command openboard -ErrorAction SilentlyContinue)) {
    Write-Error "OpenBoard is not installed or 'openboard' is not on PATH. Install OpenBoard first."
}

$TwentyUrl = Read-Host "Twenty URL [https://crm.javora.ee]"
if ([string]::IsNullOrWhiteSpace($TwentyUrl)) { $TwentyUrl = "https://crm.javora.ee" }
$ApiKey = Read-Host "Twenty API key" -AsSecureString
$ApiKeyPlain = [System.Net.NetworkCredential]::new("", $ApiKey).Password

& openboard connector add $ScriptDir --yes
& openboard connector set $ConnectorId endpoint $TwentyUrl
$ApiKeyPlain | & openboard connector set $ConnectorId api_key -
& openboard connector enable $ConnectorId
& openboard connector run $ConnectorId

Write-Host "Twenty/OpenBoard connector installed and configured."

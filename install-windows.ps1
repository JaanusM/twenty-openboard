$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ConnectorId = "twenty"

if (-not (Test-Path (Join-Path $ScriptDir "connector.json"))) {
    $TempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("twenty-openboard-" + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $TempDir | Out-Null
    $ZipPath = Join-Path $TempDir "twenty-openboard.zip"
    Invoke-WebRequest -Uri "https://github.com/JaanusM/twenty-openboard/archive/refs/heads/main.zip" -OutFile $ZipPath
    Expand-Archive -Path $ZipPath -DestinationPath $TempDir
    $ScriptDir = Join-Path $TempDir "twenty-openboard-main"
}

if (-not (Get-Command openboard -ErrorAction SilentlyContinue)) {
    Write-Error "OpenBoard is not installed or 'openboard' is not on PATH. Install OpenBoard first."
}

& openboard connector add $ScriptDir --yes

Write-Host "Twenty/OpenBoard connector installed."
Write-Host "Open OpenBoard -> Settings -> Connectors -> Twenty CRM."
Write-Host "Enter the Twenty URL and API key there, then enable the connector and run Check."

# OpenBoard ↔ Twenty connector

This connector synchronizes OpenBoard projects and tasks with a Twenty CRM workspace.

It is designed for [OpenBoard](https://github.com/igorsyrbu/openboard).

## Requirements

- OpenBoard with connector support
- A reachable Twenty instance
- A Twenty API key with permission to read metadata and create/update Projects and Tasks
- Go 1.23 or newer for building the connector

Install OpenBoard from the [OpenBoard repository](https://github.com/igorsyrbu/openboard) before installing this connector.

## 1. Create a Twenty API key

In Twenty, open **Settings → APIs & Webhooks**, create an API key, and copy it immediately.
The key is entered into OpenBoard; it should not be committed to this repository or placed in `main.go`.

## 2. Build the connector

Run these commands from the repository root:

```bash
mkdir -p bin

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=darwin GOARCH=arm64 \
  go build -o bin/twenty-darwin-arm64 .

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=darwin GOARCH=amd64 \
  go build -o bin/twenty-darwin-amd64 .

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=linux GOARCH=amd64 \
  go build -o bin/twenty-linux-amd64 .

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=linux GOARCH=arm64 \
  go build -o bin/twenty-linux-arm64 .

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=windows GOARCH=amd64 \
  go build -o bin/twenty-windows-amd64.exe .

GOCACHE=/private/tmp/twenty-openboard-gocache GOOS=windows GOARCH=arm64 \
  go build -o bin/twenty-windows-arm64.exe .
```

The supplied `connector.json` expects these filenames:

```text
macOS:  bin/twenty
Linux:  bin/twenty
Windows: bin/twenty.exe
```

For a single-platform package, copy the matching build to the expected filename. For example, on Apple Silicon:

```bash
cp bin/twenty-darwin-arm64 bin/twenty
```

## 3. Add it to OpenBoard

1. Open OpenBoard’s connector/integration settings.
2. Choose **Add connector** or **Install connector**.
3. Select this project folder, or package the folder containing `connector.json` and the matching `bin` executable.
4. Enable the connector.

The connector is scheduled to run every minute according to `connector.json`.

## 4. Configure the connector in OpenBoard

Enter these settings:

| Setting | Value |
|---|---|
| Twenty CRM URL | Your Twenty instance URL |
| API key | The key created in Twenty |
| Twenty Project ID | The ID of the corresponding Twenty project |

Each OpenBoard project that should sync to Twenty needs its own `Twenty Project ID` in the project settings.

## 5. Test the connection

Use the connector’s **Check** action. A successful result is:

```text
Connected to Twenty. Project and Task objects discovered.
```

If the check fails, verify the URL, API key, network access, and that the API key can access both the Project and Task objects.

## Quick setup scripts

On macOS, install OpenBoard first, then run:

```bash
./install-macos.sh
```

Or run it directly without cloning this repository:

```bash
curl -fsSL https://raw.githubusercontent.com/JaanusM/twenty-openboard/main/install-macos.sh | zsh
```

On Windows, install OpenBoard first, then run `install-windows.ps1` from PowerShell:

```powershell
Set-ExecutionPolicy -Scope Process Bypass
.\install-windows.ps1
```

Or run it directly from PowerShell without cloning:

```powershell
irm https://raw.githubusercontent.com/JaanusM/twenty-openboard/main/install-windows.ps1 | iex
```

Both scripts install the connector and then direct you to OpenBoard’s connector settings. Enter the Twenty URL and API key there; OpenBoard stores the key in its secure credential storage.

## Synchronization behavior

On `run`, the connector creates or updates each configured project and its tasks through Twenty’s REST API, then returns the synchronized IDs to OpenBoard. Existing records are updated when their Twenty ID is supplied; records without an ID are created.

The current connector expects OpenBoard to provide the project/task records in its connector payload. It does not yet independently download all existing Twenty projects and tasks into OpenBoard.

## Development checks

```bash
GOCACHE=/private/tmp/twenty-openboard-gocache go test ./...
GOCACHE=/private/tmp/twenty-openboard-gocache go build .
```

Never commit API keys or other secrets.

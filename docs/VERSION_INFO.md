# Version Information System

TransferMatcher includes a build-time version information system that embeds
git metadata directly into the compiled binary.

## How It Works

The version information is injected using Go's `-ldflags` flag at build time:

- **Version**: The latest git tag (e.g., `v1.0.0`). Falls back to `v0.1.0` if no tags exist.
- **GitCommit**: The short commit hash (e.g., `8bed218`).
- **GitBranch**: The current branch name (e.g., `develop`, `main`).
- **BuildDate**: The timestamp when the binary was built (UTC).

## Using the Build Scripts

### Linux/macOS

```bash
./build.sh
```

The script:
1. Queries git for the latest tag, commit hash, and branch name
2. Records the current date/time
3. Embeds all values into `internal/version` package variables via `-ldflags`
4. Produces `TransferMatcher` executable

### Windows

```batch
build.bat
```

Same process, adapted for Windows command line.

## Manual Build with Version Info

If you need to customize the build command:

```bash
VERSION="v1.0.0"
COMMIT=$(git rev-parse --short HEAD)
BRANCH=$(git rev-parse --abbrev-ref HEAD)
DATE=$(date -u +"%Y-%m-%d %H:%M:%S UTC")

go build \
  -ldflags="-X 'github.com/jolmedo/billing-reader/internal/version.Version=${VERSION}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.GitCommit=${COMMIT}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.GitBranch=${BRANCH}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.BuildDate=${DATE}'" \
  -o TransferMatcher \
  ./cmd/billing-reader
```

## Build Without Version Info

If you build without the scripts, the default values are used:

```bash
go build -o TransferMatcher ./cmd/billing-reader
```

The About dialog will show:
- Version: `dev`
- Branch: `unknown`
- Commit: `unknown`
- Built: `unknown`

## Viewing Version Information

Once built with version info, users can view it in the app:

**Help → About TransferMatcher**

The dialog displays:
- Version number (from git tag)
- Git branch
- Git commit hash
- Build date and time
- Author and company information
- Technologies used

## Implementation Details

The version system uses three components:

1. **`internal/version/version.go`**: Package that holds version variables.
   These variables are set to default values (`dev`, `unknown`) and are
   overridden at build time via `-ldflags`.

2. **Build scripts** (`build.sh`, `build.bat`): Shell scripts that query git
   and invoke `go build` with the appropriate `-ldflags`.

3. **About dialog** (`internal/ui/app.go`): The UI displays the version
   information by importing and reading the `internal/version` package.

## Creating Git Tags

To set version numbers, use git tags:

```bash
# Create an annotated tag
git tag -a v1.0.0 -m "Release version 1.0.0"

# Push the tag to remote
git push origin v1.0.0

# Build with the new version
./build.sh
```

The build script automatically detects the latest tag.

## Benefits

- **No manual version file updates**: Version is automatically derived from git.
- **Traceability**: Know exactly which commit and branch produced a binary.
- **Debugging**: Users can report the exact version when filing issues.
- **Build verification**: Confirms when the binary was built and on which branch.

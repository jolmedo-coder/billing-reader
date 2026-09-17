# Git Version Information Implementation

## Overview

Implemented a build-time version injection system that embeds git metadata
(tag, branch, commit hash, and build date) into TransferMatcher's About dialog.

## What Was Implemented

### 1. Version Package (`internal/version/version.go`)

Created a new package that holds version variables:
- `Version`: Git tag or `"dev"` (default)
- `GitCommit`: Short commit hash or `"unknown"`
- `GitBranch`: Current branch or `"unknown"`
- `BuildDate`: Build timestamp or `"unknown"`

These variables have default values but are overridden at build time via
`-ldflags`.

### 2. Updated About Dialog (`internal/ui/app.go`)

Modified the `onAbout()` function to display the version information:
- Version number
- Git branch
- Git commit hash
- Build date
- Author information (Jorge Olmedo)
- Company (Freelance)
- Tech stack (Golang)
- Year (2026)

### 3. Build Scripts

Created automated build scripts that:
- Query git for the latest tag, commit, and branch
- Record the build timestamp
- Inject all values using Go's `-ldflags`
- Produce the `TransferMatcher` executable

**Linux/macOS:** `build.sh`
**Windows:** `build.bat`

Both scripts automatically fall back to sensible defaults if git information
is unavailable (e.g., `v0.1.0` for version if no tags exist).

### 4. Documentation Updates

Updated:
- **README.md**: Added "Building" section explaining both quick and
  recommended build methods, with emphasis on using the build scripts for
  version injection.
- **docs/WINDOWS.md**: Updated build instructions to include `build.bat`
  and explain the version system.
- **docs/VERSION_INFO.md**: New comprehensive guide explaining the version
  system, how to use it, how to create tags, and implementation details.

## Usage

### Building with Version Info

**Linux/macOS:**
```bash
./build.sh
```

**Windows:**
```batch
build.bat
```

### Viewing Version Info

Run the app, then:
**Help → About TransferMatcher**

The dialog shows:
```
TransferMatcher

Version: v0.1.0
Branch: develop
Commit: 8bed218
Built: 2026-09-17 23:07:13 UTC

Author: Jorge Olmedo
Company: Freelance
Tech: Desktop Application with Golang
Year: 2026
```

### Creating Version Tags

```bash
git tag -a v1.0.0 -m "Release 1.0.0"
git push origin v1.0.0
./build.sh
```

The build script automatically detects and uses the new tag.

## Implementation Approach

Used the `-ldflags` approach as requested by the user. This is a compile-time
injection method that:

1. Uses Go's `-X` linker flag to set package-level variables
2. Requires no runtime git access
3. Produces a completely self-contained binary
4. Is the standard Go approach for version embedding

Alternative approaches that were **not** used:
- Runtime git command execution (requires git at runtime)
- Embedded version file (requires manual updates)
- Build-time code generation (more complex)

## Benefits

- **Zero runtime dependencies**: No git required to run the app
- **Automatic**: Version is derived from git, no manual editing
- **Traceable**: Users can report exact version when filing issues
- **Standard**: Uses Go's recommended `-ldflags` approach
- **Cross-platform**: Works on Linux, macOS, and Windows

## Files Created/Modified

**New files:**
- `internal/version/version.go` - Version package
- `build.sh` - Linux/macOS build script
- `build.bat` - Windows build script
- `docs/VERSION_INFO.md` - Comprehensive version system documentation

**Modified files:**
- `internal/ui/app.go` - Updated About dialog to use version package
- `README.md` - Added building section with version info instructions
- `docs/WINDOWS.md` - Updated build instructions for Windows

## Testing

All existing tests pass:
```bash
go test ./...
```

Code quality checks:
```bash
go vet ./...
gofmt -l .
```

Build verification:
```bash
./build.sh
# Successfully produces ./TransferMatcher with embedded version info
```

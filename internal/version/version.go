// Package version holds build-time version information injected via ldflags.
package version

// These variables are set at build time using -ldflags.
// Example: go build -ldflags="-X 'github.com/jolmedo/billing-reader/internal/version.Version=v1.0.0'"
var (
	Version   = "dev"     // Git tag or semantic version
	GitCommit = "unknown" // Short commit hash
	GitBranch = "unknown" // Git branch name
	BuildDate = "unknown" // Build timestamp
)

// Full returns a complete version string with git information.
func Full() string {
	return Version + " (" + GitCommit + " on " + GitBranch + ")"
}

// Short returns just the version number.
func Short() string {
	return Version
}

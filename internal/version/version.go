package version

// These values are overridden at build time with -ldflags "-X ...".
var (
	Version   = "0.1.1-dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

const ProductName = "SpeedVPN Tunnel Panel"
const BinaryName = "speedvpntunell"

// RepoSlug is overridden at build time with
// -ldflags "-X speedvpntunell/internal/version.RepoSlug=owner/repo".
var RepoSlug = "behnammasoomi/speedvpntunell"

// InstallURL returns the default one-line installer URL for the repository.
func InstallURL() string {
	return "https://raw.githubusercontent.com/" + RepoSlug + "/main/scripts/install.sh"
}

// ReleaseBaseURL returns the GitHub release download base for the repository.
func ReleaseBaseURL() string {
	return "https://github.com/" + RepoSlug + "/releases/latest/download"
}

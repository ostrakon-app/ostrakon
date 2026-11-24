// Package buildinfo carries the build identity of the binary. The variables are
// overridden at link time (see api/Dockerfile):
//
//	-ldflags "-X github.com/ostrakon-app/ostrakon/api/internal/buildinfo.Version=v1.2.3"
//
// A plain `go build` / `go run` keeps the defaults.
package buildinfo

// Set by -ldflags -X. They must stay string variables initialised to a literal.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info is a snapshot of the build identity.
type Info struct {
	Version   string
	Commit    string
	BuildDate string
}

// Get returns the build identity of the running binary.
func Get() Info {
	return Info{Version: Version, Commit: Commit, BuildDate: BuildDate}
}

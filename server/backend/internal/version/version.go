package version

import "fmt"

// Build-time metadata populated via Go -ldflags during release builds.
var (
	Version   = "dev"
	Commit    = "none"
	BuildTime = "unknown"
)

// Info describes the running server build metadata.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildTime string `json:"buildTime"`
}

// Current returns the active build metadata snapshot.
func Current() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
	}
}

// String formats build metadata for CLI version flags and startup logs.
func (i Info) String() string {
	return fmt.Sprintf("ozon-server %s (commit=%s, built=%s)", i.Version, i.Commit, i.BuildTime)
}

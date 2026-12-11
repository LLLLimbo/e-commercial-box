package version

import "testing"

func TestCurrentAndString(t *testing.T) {
	origVer, origCommit, origTime := Version, Commit, BuildTime
	t.Cleanup(func() {
		Version = origVer
		Commit = origCommit
		BuildTime = origTime
	})

	Version = "1.2.3"
	Commit = "abc12345"
	BuildTime = "2026-12-11T00:00:00Z"

	got := Current()
	if got.Version != "1.2.3" || got.Commit != "abc12345" || got.BuildTime != "2026-12-11T00:00:00Z" {
		t.Fatalf("unexpected Info: %+v", got)
	}
	want := "ozon-server 1.2.3 (commit=abc12345, built=2026-12-11T00:00:00Z)"
	if got.String() != want {
		t.Fatalf("got %q, want %q", got.String(), want)
	}
}

package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// NormalizeReleasePlatform maps client/Tauri platform identifiers (such as darwin-aarch64)
// onto the canonical backend ReleasePlatform values.
func NormalizeReleasePlatform(p string) ReleasePlatform {
	clean := strings.ToLower(strings.TrimSpace(p))
	switch clean {
	case "darwin-aarch64":
		return ReleasePlatformMacOSArm64
	case "darwin-x86_64":
		return ReleasePlatformMacOSX64
	default:
		return ReleasePlatform(clean)
	}
}

// IsValidReleasePlatform reports whether p is one of the supported desktop platforms.
func IsValidReleasePlatform(p string) bool {
	switch ReleasePlatform(p) {
	case ReleasePlatformWindowsX64, ReleasePlatformMacOSArm64, ReleasePlatformMacOSX64,
		ReleaseGPUIWindowsX64, ReleaseGPUIMacOSArm64, ReleaseGPUIMacOSX64:
		return true
	default:
		return false
	}
}

// CompareSemVer compares two semantic versions (major.minor.patch, optional leading 'v' or pre-release suffix).
// Returns -1 if a < b, 0 if a == b, and 1 if a > b.
func CompareSemVer(a, b string) (int, error) {
	pa, err := parseSemVer(a)
	if err != nil {
		return 0, err
	}
	pb, err := parseSemVer(b)
	if err != nil {
		return 0, err
	}
	for i := range 3 {
		if pa[i] < pb[i] {
			return -1, nil
		}
		if pa[i] > pb[i] {
			return 1, nil
		}
	}
	return 0, nil
}

func parseSemVer(v string) ([3]int, error) {
	var parts [3]int
	clean := strings.TrimSpace(strings.TrimPrefix(v, "v"))
	if idx := strings.IndexAny(clean, "-+"); idx >= 0 {
		clean = clean[:idx]
	}
	segs := strings.Split(clean, ".")
	if len(segs) != 3 {
		return parts, fmt.Errorf("invalid semver %q", v)
	}
	for i, s := range segs {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return parts, fmt.Errorf("invalid semver segment %q", v)
		}
		parts[i] = n
	}
	return parts, nil
}

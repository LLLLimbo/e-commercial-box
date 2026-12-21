package ops

import (
	"context"
	"testing"

	"e-commercial-box/server/backend/internal/domain"
)

func TestNativePackageRequiresMatchingUpdateChannel(t *testing.T) {
	for _, tc := range []struct {
		platform domain.ReleasePlatform
		name     string
		valid    bool
	}{
		{"gpui-macos-aarch64", "toolbox.pkg", true},
		{"gpui-macos-x86_64", "toolbox.pkg", true},
		{"gpui-windows-x86_64", "toolbox-setup.exe", true},
		{"gpui-windows-x86_64", "toolbox.pkg", false},
		{"gpui-macos-x86_64", "toolbox.app.tar.gz", false},
		{"macos-aarch64", "toolbox.pkg", false},
		{"windows-x86_64", "ozon-toolbox-gpui-1.1.2-windows-x86_64-setup.exe", false},
	} {
		_, _, err := validateReleaseArtifactMeta(tc.platform, "1.2.0", tc.name, 1200)
		if (err == nil) != tc.valid {
			t.Errorf("%s %s: valid = %v, error = %v", tc.platform, tc.name, tc.valid, err)
		}
	}
}

func TestReleaseMetadataCannotCrossChannels(t *testing.T) {
	for _, tc := range []struct {
		platform domain.ReleasePlatform
		key      string
		url      string
	}{
		{"gpui-macos-aarch64", "assets/releases/macos-aarch64/2.0.0/old.app.tar.gz", "https://example.org/old.app.tar.gz"},
		{"windows-x86_64", "assets/releases/gpui-windows-x86_64/2.0.0/setup.exe", "https://example.org/setup.exe"},
		{"gpui-windows-x86_64", "assets/releases/gpui-windows-x86_64/2.0.0/setup.exe", "https://example.org/old.msi"},
	} {
		err := validateRelease(AppRelease{Platform: tc.platform, Version: "2.0.0", MinRequiredVersion: "1.0.0", DownloadURL: tc.url, OSSObjectKey: tc.key, Ed25519Signature: "sample", Status: "published"})
		if !domain.IsCode(err, domain.CodeInvalidArgument) {
			t.Errorf("unexpected channel accepted %v", tc)
		}
	}
}

func TestSameVersionHasIndependentNativeAndLegacyPackages(t *testing.T) {
	db := openOpsTestDB(t)
	defer db.Close()
	svc, err := NewService(db, openOpsTestStorage(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	const version = "99.1.0"
	packages := map[domain.ReleasePlatform]string{
		"gpui-macos-aarch64": "toolbox.pkg",
		"macos-aarch64":      "toolbox.app.tar.gz",
	}
	for platform, name := range packages {
		rel, err := svc.CreateRelease(ctx, CreateReleaseRequest{
			Platform: platform, Version: version, MinRequiredVersion: "1.0.0", Status: "published",
			DownloadURL: "https://example.org/" + name, OSSObjectKey: "assets/releases/" + string(platform) + "/" + version + "/" + name,
			Ed25519Signature: "example-signature",
		})
		if err != nil {
			t.Fatal(err)
		}
		defer svc.DeleteRelease(ctx, rel.ID)
	}
	for platform, name := range packages {
		update, ok, err := svc.CheckUpdate(ctx, platform, "0.8.0")
		if err != nil || !ok || update.URL != "https://example.org/"+name || !update.IsForce {
			t.Fatalf("channel %s got %+v, error = %v", platform, update, err)
		}
	}
}

package ops

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	smithyhttp "github.com/aws/smithy-go/transport/http"

	"e-commercial-box/server/backend/internal/domain"
	"e-commercial-box/server/backend/internal/service/storage"
)

type ioReader = io.Reader

var allowedReleaseExtensions = []string{
	".exe", ".msi", ".dmg", ".zip", ".tar.gz", ".tgz", ".appimage", ".sig", ".pkg",
}

func stageArtifactToTempFile(body io.Reader, declaredSize int64) (*os.File, string, int64, error) {
	tmpFile, err := os.CreateTemp("", "release-artifact-*")
	if err != nil {
		return nil, "", 0, err
	}
	cleanup := func() {
		name := tmpFile.Name()
		_ = tmpFile.Close()
		_ = os.Remove(name)
	}

	hasher := sha256.New()
	written, err := io.Copy(tmpFile, io.TeeReader(io.LimitReader(body, maxReleaseArtifactBytes+1), hasher))
	if err != nil {
		cleanup()
		return nil, "", 0, err
	}
	if written == 0 || written > maxReleaseArtifactBytes {
		cleanup()
		return nil, "", 0, domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "release artifact size out of range (1B - 300MB)")
	}
	if declaredSize > 0 && written != declaredSize {
		cleanup()
		return nil, "", 0, domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "uploaded file size mismatch")
	}
	if _, err := tmpFile.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, "", 0, err
	}
	return tmpFile, hex.EncodeToString(hasher.Sum(nil)), written, nil
}

func validateReleaseArtifactMeta(platform domain.ReleasePlatform, version, filename string, size int64) (key, cleanName string, err error) {
	if !domain.IsValidReleasePlatform(string(platform)) {
		return "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid release platform")
	}
	cleanVer := strings.TrimSpace(version)
	if _, err := domain.CompareSemVer(cleanVer, "0.0.0"); err != nil {
		return "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "invalid version semver")
	}
	cleanName = strings.TrimSpace(filename)
	if !isAllowedReleaseFilename(cleanName) || !matchesChannel(platform, cleanName) {
		return "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "unsupported or unsafe release filename")
	}
	if size <= 0 {
		return "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, "fileSize must be positive")
	}
	if size > maxReleaseArtifactBytes {
		return "", "", domain.NewError(domain.CodeFileTooLarge, http.StatusBadRequest, "release artifact exceeds 300MB limit")
	}
	key, err = storage.ReleaseAssetKey(string(platform), cleanVer, cleanName)
	if err != nil {
		return "", "", domain.NewError(domain.CodeInvalidArgument, http.StatusBadRequest, err.Error())
	}
	return key, cleanName, nil
}

func validChannelAssets(r AppRelease) bool {
	prefix := storage.PrefixAssetsReleases
	if strings.HasPrefix(string(r.Platform), "gpui-") {
		if !strings.HasPrefix(r.OSSObjectKey, prefix+string(r.Platform)+"/"+r.Version+"/") {
			return false
		}
	} else if strings.HasPrefix(r.OSSObjectKey, prefix+"gpui-") {
		return false
	}
	location, err := url.Parse(r.DownloadURL)
	return err == nil && matchesChannel(r.Platform, path.Base(r.OSSObjectKey)) &&
		matchesChannel(r.Platform, path.Base(location.Path))
}

func matchesChannel(platform domain.ReleasePlatform, name string) bool {
	lower := strings.ToLower(name)
	switch platform {
	case domain.ReleaseGPUIWindowsX64:
		return strings.HasSuffix(lower, ".exe")
	case domain.ReleaseGPUIMacOSArm64, domain.ReleaseGPUIMacOSX64:
		return strings.HasSuffix(lower, ".pkg")
	default:
		return !strings.HasSuffix(lower, ".pkg") && !strings.HasPrefix(lower, "ozon-toolbox-gpui-")
	}
}

func isAllowedReleaseFilename(name string) bool {
	if name == "" || len(name) > 160 || strings.ContainsAny(name, `/\`) {
		return false
	}
	lower := strings.ToLower(name)
	for _, ext := range allowedReleaseExtensions {
		if strings.HasSuffix(lower, ext) && len(lower) > len(ext) {
			return true
		}
	}
	return false
}

func isStorageObjectNotFound(err error) bool {
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "NotFound") || strings.Contains(msg, "NoSuchKey") || strings.Contains(msg, "StatusCode: 404")
}

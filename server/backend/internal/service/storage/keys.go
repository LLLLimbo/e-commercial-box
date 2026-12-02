package storage

import (
	"fmt"
	"path"
	"strings"
)

const (
	PrefixEphemeralUploads   = "ephemeral/uploads/"
	PrefixEphemeralGenerated = "ephemeral/generated/"
	PrefixEphemeral          = "ephemeral/"
	PrefixAssetsReleases     = "assets/releases/"
	PrefixAssetsWechatGroups = "assets/wechat-groups/"
)

// EphemeralUploadKey returns ephemeral/uploads/{user_id}/{project_id}/{asset_id}.{ext}.
func EphemeralUploadKey(userID, projectID, assetID, ext string) (string, error) {
	return buildAssetKey(PrefixEphemeralUploads, userID, projectID, assetID, ext)
}

// EphemeralGeneratedKey returns ephemeral/generated/{user_id}/{project_id}/{asset_id}.{ext}.
func EphemeralGeneratedKey(userID, projectID, assetID, ext string) (string, error) {
	return buildAssetKey(PrefixEphemeralGenerated, userID, projectID, assetID, ext)
}

// ReleaseAssetKey returns assets/releases/{platform}/{version}/{filename}.
func ReleaseAssetKey(platform, version, filename string) (string, error) {
	for _, seg := range []string{platform, version, filename} {
		if err := validateSegment(seg); err != nil {
			return "", err
		}
	}
	return PrefixAssetsReleases + platform + "/" + version + "/" + filename, nil
}

// SupportGroupQRKey returns assets/wechat-groups/{group_id}/{uuid}.png.
func SupportGroupQRKey(groupID, assetUUID string) (string, error) {
	if err := validateSegment(groupID); err != nil {
		return "", err
	}
	if err := validateSegment(assetUUID); err != nil {
		return "", err
	}
	return PrefixAssetsWechatGroups + groupID + "/" + assetUUID + ".png", nil
}

// IsEphemeralKey reports whether key resides under the 7-day ephemeral/ lifecycle prefix.
func IsEphemeralKey(key string) bool {
	return strings.HasPrefix(key, PrefixEphemeral)
}

// IsPermanentAssetKey reports whether key resides under the long-term assets/ prefix.
func IsPermanentAssetKey(key string) bool {
	return strings.HasPrefix(key, PrefixAssetsReleases) || strings.HasPrefix(key, PrefixAssetsWechatGroups)
}

func buildAssetKey(prefix, userID, projectID, assetID, ext string) (string, error) {
	for _, seg := range []string{userID, projectID, assetID} {
		if err := validateSegment(seg); err != nil {
			return "", err
		}
	}
	cleanExt := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(ext)), ".")
	if cleanExt == "" || strings.ContainsAny(cleanExt, `/\.`) {
		return "", fmt.Errorf("invalid file extension %q", ext)
	}
	return prefix + userID + "/" + projectID + "/" + assetID + "." + cleanExt, nil
}

func validateSegment(seg string) error {
	trimmed := strings.TrimSpace(seg)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return fmt.Errorf("invalid key segment %q", seg)
	}
	if strings.ContainsAny(trimmed, `/\`) || path.Clean(trimmed) != trimmed {
		return fmt.Errorf("unsafe key segment %q", seg)
	}
	return nil
}

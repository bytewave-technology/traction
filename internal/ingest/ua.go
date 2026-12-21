package ingest

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// CookielessDistinctID derives a privacy-preserving daily visitor identifier from
// UTC date + project ID + client IP + User-Agent without storing cookies or raw IPs.
func CookielessDistinctID(projectID, clientIP, userAgent string, now time.Time) string {
	day := now.UTC().Format("2006-01-02")
	h := sha256.New()
	_, _ = h.Write([]byte(day))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(projectID))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(clientIP))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(userAgent))
	return "anon_" + hex.EncodeToString(h.Sum(nil)[:12])
}

type UAInfo struct {
	DeviceType string
	Browser    string
	OS         string
}

func ParseUserAgent(ua string) UAInfo {
	low := strings.ToLower(ua)
	info := UAInfo{
		DeviceType: "desktop",
		Browser:    "Other",
		OS:         "Other",
	}
	if low == "" {
		info.Browser = "Unknown"
		info.OS = "Unknown"
		return info
	}

	// Device type
	switch {
	case strings.Contains(low, "bot") || strings.Contains(low, "spider") || strings.Contains(low, "crawl"):
		info.DeviceType = "bot"
	case strings.Contains(low, "ipad") || strings.Contains(low, "tablet") || (strings.Contains(low, "android") && !strings.Contains(low, "mobile")):
		info.DeviceType = "tablet"
	case strings.Contains(low, "mobile") || strings.Contains(low, "iphone") || strings.Contains(low, "android"):
		info.DeviceType = "mobile"
	default:
		info.DeviceType = "desktop"
	}

	// Browser (order matters because Chrome/Edge/Opera include Safari/Chrome tokens)
	switch {
	case strings.Contains(low, "edg/") || strings.Contains(low, "edge/"):
		info.Browser = "Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		info.Browser = "Opera"
	case strings.Contains(low, "firefox/") || strings.Contains(low, "fxios/"):
		info.Browser = "Firefox"
	case strings.Contains(low, "chrome/") || strings.Contains(low, "crios/"):
		info.Browser = "Chrome"
	case strings.Contains(low, "safari/"):
		info.Browser = "Safari"
	case strings.Contains(low, "curl/"):
		info.Browser = "cURL"
	}

	// OS
	switch {
	case strings.Contains(low, "iphone") || strings.Contains(low, "ipad") || strings.Contains(low, "cpu os"):
		info.OS = "iOS"
	case strings.Contains(low, "android"):
		info.OS = "Android"
	case strings.Contains(low, "windows"):
		info.OS = "Windows"
	case strings.Contains(low, "mac os x") || strings.Contains(low, "macintosh"):
		info.OS = "macOS"
	case strings.Contains(low, "cros"):
		info.OS = "ChromeOS"
	case strings.Contains(low, "linux"):
		info.OS = "Linux"
	}

	return info
}

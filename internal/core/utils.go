package core

import (
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	reSlug   = regexp.MustCompile(`[^A-Za-z0-9_\-]+`)
	rePid    = regexp.MustCompile(`^[A-Za-z0-9_\-.]+$`)
	rePrefix = regexp.MustCompile(`[^A-Za-z0-9_\-]+`)
)

// Slugify ubah nama file/project jadi slug aman untuk nama folder.
func Slugify(name string) string {
	name = strings.TrimSuffix(name, filepath.Ext(name))
	name = strings.ToLower(strings.Trim(reSlug.ReplaceAllString(name, "-"), "-"))
	if len(name) > 40 {
		name = name[:40]
	}
	if name == "" {
		return "project"
	}
	return name
}

// NewProjectID = timestamp + slug, supaya unik dan urut secara alami.
func NewProjectID(originalName string) string {
	return time.Now().Format("20060102-150405") + "_" + Slugify(originalName)
}

// IsValidPid mencegah path traversal dari input user.
func IsValidPid(pid string) bool {
	return pid != "" && !strings.Contains(pid, "..") && rePid.MatchString(pid)
}

func ProjectDir(pid string) string { return filepath.Join(ProjectsDir, pid) }

func ProjectPath(pid string, parts ...string) string {
	return filepath.Join(append([]string{ProjectsDir, pid}, parts...)...)
}

func HumanSize(n float64) string {
	for _, unit := range []string{"B", "KB", "MB", "GB", "TB"} {
		if n < 1024 {
			return fmt.Sprintf("%.1f %s", n, unit)
		}
		n /= 1024
	}
	return fmt.Sprintf("%.1f PB", n)
}

func SafePrefix(v string) string {
	out := rePrefix.ReplaceAllString(v, "")
	if out == "" {
		return "frame"
	}
	return out
}

func NowISO() string { return time.Now().Format("2006-01-02T15:04:05") }

func round(x float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(x*p) / p
}

// ---- pembacaan parameter JSON yang longgar (angka bisa datang sebagai string) ----

func ToInt(v any, def int) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil {
			return n
		}
	case bool:
		if x {
			return 1
		}
		return 0
	}
	return def
}

func ToFloat(v any, def float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
	}
	return def
}

func ToString(v any, def string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return def
}

func ToBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != ""
	}
	return false
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

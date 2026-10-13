// Package core berisi logika inti: konfigurasi, video, penyimpanan project,
// dan ekstraksi frame.
package core

import (
	"os"
	"path/filepath"
)

// Format video yang boleh diunggah.
var AllowedExt = map[string]bool{
	".mp4": true, ".avi": true, ".mov": true, ".mkv": true, ".webm": true, ".flv": true,
	".wmv": true, ".m4v": true, ".mpg": true, ".mpeg": true, ".3gp": true, ".ts": true,
}

const (
	MaxUpload = 8 << 30 // 8 GB
	MaxFrames = 20000   // pengaman per project
)

// ProjectsDir = folder tempat semua project disimpan. Diisi lewat SetDataDir.
var ProjectsDir string

// DefaultDataDir: %LOCALAPPDATA%\VideoToFrame (bisa ditulis tanpa hak admin,
// tidak ikut tersinkron OneDrive seperti folder Documents).
func DefaultDataDir() string {
	if d := os.Getenv("VTF_DATA_DIR"); d != "" {
		return d
	}
	base, err := os.UserCacheDir() // Windows: %LOCALAPPDATA%
	if err != nil {
		base = "."
	}
	return filepath.Join(base, "VideoToFrame")
}

// SetDataDir menentukan folder data dan membuat folder projects di dalamnya.
func SetDataDir(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	ProjectsDir = filepath.Join(abs, "projects")
	return os.MkdirAll(ProjectsDir, 0o755)
}

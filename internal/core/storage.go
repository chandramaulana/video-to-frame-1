package core

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
)

type Frame struct {
	File  string  `json:"file"`
	Index int     `json:"index"`
	Time  float64 `json:"time"`
	W     int     `json:"w"`
	H     int     `json:"h"`
	Size  int64   `json:"size"`
}

// Meta = isi meta.json (format sama dengan versi Python, jadi project lama tetap terbaca).
type Meta struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	OriginalFilename string         `json:"original_filename,omitempty"`
	VideoFile        string         `json:"video_file"`
	VideoSize        int64          `json:"video_size"`
	VideoSizeH       string         `json:"video_size_h"`
	VideoInfo        VideoInfo      `json:"video_info"`
	CreatedAt        string         `json:"created_at"`
	Status           string         `json:"status"`
	Frames           []Frame        `json:"frames"`
	Params           map[string]any `json:"params,omitempty"`
	FrameCount       int            `json:"frame_count"`
	Skipped          int            `json:"skipped"`
	ExtractedAt      string         `json:"extracted_at,omitempty"`
	Error            string         `json:"error,omitempty"`
}

// metaMu menjaga baca-ubah-tulis meta.json dari request & worker yang bersamaan.
var metaMu sync.Mutex

func metaPath(pid string) string { return ProjectPath(pid, "meta.json") }

func ReadMeta(pid string) *Meta {
	b, err := os.ReadFile(metaPath(pid))
	if err != nil {
		return nil
	}
	var m Meta
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	if m.Frames == nil {
		m.Frames = []Frame{}
	}
	return &m
}

func WriteMeta(pid string, m *Meta) error {
	if m.Frames == nil {
		m.Frames = []Frame{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	// tulis ke file sementara lalu rename, supaya meta tidak pernah setengah jadi
	tmp := metaPath(pid) + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, metaPath(pid))
}

// UpdateMeta membaca, mengubah lewat fn, lalu menyimpan meta secara atomik.
func UpdateMeta(pid string, fn func(m *Meta)) (*Meta, error) {
	metaMu.Lock()
	defer metaMu.Unlock()
	m := ReadMeta(pid)
	if m == nil {
		return nil, errors.New("Project tidak ditemukan.")
	}
	fn(m)
	return m, WriteMeta(pid, m)
}

type ProjectSummary struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CreatedAt  string  `json:"created_at"`
	FrameCount int     `json:"frame_count"`
	Status     string  `json:"status"`
	Error      *string `json:"error"`
	Thumb      *string `json:"thumb"`
	SizeH      string  `json:"size_h"`
	VideoSizeH string  `json:"video_size_h"`
	Duration   float64 `json:"duration"`
	Resolution string  `json:"resolution"`
}

// ListProjects — ringkasan semua project, terbaru di atas.
func ListProjects() []ProjectSummary {
	items := []ProjectSummary{}
	entries, err := os.ReadDir(ProjectsDir)
	if err != nil {
		return items
	}
	dim := func(n int) string {
		if n == 0 {
			return "?"
		}
		return strconv.Itoa(n)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		m := ReadMeta(e.Name())
		if m == nil {
			continue
		}
		var size int64
		for _, f := range m.Frames {
			size += f.Size
		}
		s := ProjectSummary{
			ID: e.Name(), Name: m.Name, CreatedAt: m.CreatedAt,
			FrameCount: len(m.Frames), Status: m.Status,
			SizeH: HumanSize(float64(size)), VideoSizeH: m.VideoSizeH,
			Duration:   m.VideoInfo.Duration,
			Resolution: dim(m.VideoInfo.Width) + "x" + dim(m.VideoInfo.Height),
		}
		if s.Name == "" {
			s.Name = e.Name()
		}
		if s.Status == "" {
			s.Status = "unknown"
		}
		if s.VideoSizeH == "" {
			s.VideoSizeH = "-"
		}
		if m.Error != "" {
			s.Error = &m.Error
		}
		if len(m.Frames) > 0 {
			s.Thumb = &m.Frames[0].File
		}
		items = append(items, s)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	return items
}

func ProjectExists(pid string) bool {
	st, err := os.Stat(ProjectDir(pid))
	return err == nil && st.IsDir()
}

func DeleteProject(pid string) bool {
	if !ProjectExists(pid) {
		return false
	}
	return os.RemoveAll(ProjectDir(pid)) == nil
}

// InvalidateZip membuang ZIP lama supaya tidak basi setelah frame berubah.
func InvalidateZip(pid string) {
	_ = os.Remove(ProjectPath(pid, "download.zip"))
}

type DeleteResult struct {
	OK        bool `json:"ok"`
	Removed   int  `json:"removed"`
	Remaining int  `json:"remaining"`
}

// DeleteFrames menghapus sebagian frame (permanen) lalu memperbarui meta.
func DeleteFrames(pid string, files []string) (*DeleteResult, error) {
	set := map[string]bool{}
	for _, f := range files {
		set[f] = true
	}
	res := &DeleteResult{OK: true}
	_, err := UpdateMeta(pid, func(m *Meta) {
		kept := []Frame{}
		for _, fr := range m.Frames {
			if !set[fr.File] {
				kept = append(kept, fr)
				continue
			}
			err := os.Remove(ProjectPath(pid, "frames", fr.File))
			if err != nil && !os.IsNotExist(err) {
				kept = append(kept, fr) // gagal hapus -> tetap dicatat
				continue
			}
			res.Removed++
		}
		m.Frames = kept
		m.FrameCount = len(kept)
		res.Remaining = len(kept)
	})
	if err != nil {
		return nil, err
	}
	InvalidateZip(pid)
	return res, nil
}

// BuildZip membangun (atau memakai ulang) ZIP berisi frame + info.json.
// Mengembalikan path ZIP dan nama file unduhan.
func BuildZip(pid string) (string, string, error) {
	m := ReadMeta(pid)
	if m == nil {
		return "", "", errors.New("Project tidak ditemukan")
	}
	if len(m.Frames) == 0 {
		return "", "", errors.New("Belum ada frame untuk diunduh")
	}
	zpath := ProjectPath(pid, "download.zip")
	framesDir := ProjectPath(pid, "frames")
	name := pid
	if m.Name != "" {
		name = Slugify(m.Name)
	}
	name += "_frames.zip"

	// bangun ulang hanya kalau ZIP lebih tua dari frame terbaru
	if zst, err := os.Stat(zpath); err == nil {
		fresh := true
		for _, f := range m.Frames {
			if st, err := os.Stat(filepath.Join(framesDir, f.File)); err == nil && st.ModTime().After(zst.ModTime()) {
				fresh = false
				break
			}
		}
		if fresh {
			return zpath, name, nil
		}
	}

	tmp := zpath + ".tmp"
	if err := writeZip(tmp, framesDir, m); err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	os.Remove(zpath)
	return zpath, name, os.Rename(tmp, zpath)
}

func writeZip(path, framesDir string, m *Meta) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer out.Close()
	z := zip.NewWriter(out)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(w, 6)
	})
	for _, f := range m.Frames {
		src, err := os.Open(filepath.Join(framesDir, f.File))
		if err != nil {
			continue
		}
		w, err := z.Create("images/" + f.File)
		if err == nil {
			_, err = io.Copy(w, src)
		}
		src.Close()
		if err != nil {
			return err
		}
	}
	info, _ := json.MarshalIndent(map[string]any{
		"project":     m.Name,
		"created_at":  m.CreatedAt,
		"video_info":  m.VideoInfo,
		"params":      m.Params,
		"frame_count": len(m.Frames),
	}, "", "  ")
	w, err := z.Create("info.json")
	if err != nil {
		return err
	}
	if _, err := w.Write(info); err != nil {
		return err
	}
	return z.Close()
}

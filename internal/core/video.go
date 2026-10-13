package core

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"sort"
	"strconv"
	"strings"
)

type VideoInfo struct {
	FPS         float64 `json:"fps"`
	TotalFrames int     `json:"total_frames"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Duration    float64 `json:"duration"`
}

type probeOut struct {
	Streams []struct {
		Width        int               `json:"width"`
		Height       int               `json:"height"`
		AvgFrameRate string            `json:"avg_frame_rate"`
		RFrameRate   string            `json:"r_frame_rate"`
		NbFrames     string            `json:"nb_frames"`
		Duration     string            `json:"duration"`
		Tags         map[string]string `json:"tags"`
		SideDataList []struct {
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func parseRate(s string) float64 {
	num, den, ok := strings.Cut(s, "/")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	if !ok {
		return n
	}
	d, err := strconv.ParseFloat(den, 64)
	if err != nil || d == 0 {
		return 0
	}
	return n / d
}

// ProbeVideo membaca metadata video lewat ffprobe.
func ProbeVideo(path string) (VideoInfo, error) {
	var vi VideoInfo
	out, err := toolCmd(context.Background(), "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height,avg_frame_rate,r_frame_rate,nb_frames,duration:stream_tags=rotate:stream_side_data=rotation:format=duration",
		"-of", "json", path).Output()
	if err != nil {
		var ee *exec.Error
		if errors.As(err, &ee) {
			return vi, errors.New("ffprobe tidak ditemukan. Pastikan folder ffmpeg ada di samping aplikasi.")
		}
		return vi, errors.New("Video tidak bisa dibaca / codec tidak didukung.")
	}
	var p probeOut
	if json.Unmarshal(out, &p) != nil || len(p.Streams) == 0 || p.Streams[0].Width == 0 {
		return vi, errors.New("Video tidak bisa dibaca / codec tidak didukung.")
	}
	s := p.Streams[0]

	fps := parseRate(s.AvgFrameRate)
	if fps <= 0 || fps > 1000 {
		fps = parseRate(s.RFrameRate)
	}
	// sebagian container melaporkan fps ngawur
	if fps <= 0 || math.IsNaN(fps) || fps > 1000 {
		fps = 25
	}

	dur, _ := strconv.ParseFloat(s.Duration, 64)
	if dur <= 0 {
		dur, _ = strconv.ParseFloat(p.Format.Duration, 64)
	}
	total, _ := strconv.Atoi(s.NbFrames)
	if total <= 0 && dur > 0 {
		total = int(math.Round(dur * fps)) // mkv/webm tidak mencatat jumlah frame
	}

	// ffmpeg memutar frame otomatis sesuai metadata rotasi (video HP)
	w, h := s.Width, s.Height
	rot := 0.0
	if r, err := strconv.ParseFloat(s.Tags["rotate"], 64); err == nil {
		rot = r
	}
	for _, sd := range s.SideDataList {
		if sd.Rotation != 0 {
			rot = sd.Rotation
		}
	}
	if int(math.Abs(rot))%180 == 90 {
		w, h = h, w
	}

	vi = VideoInfo{FPS: round(fps, 3), TotalFrames: total, Width: w, Height: h}
	if total > 0 {
		vi.Duration = round(float64(total)/fps, 2)
	}
	return vi, nil
}

// BuildIndexList menyusun daftar index frame yang akan diambil sesuai mode.
func BuildIndexList(info VideoInfo, params map[string]any) []int {
	total, fps, duration := info.TotalFrames, info.FPS, info.Duration

	start := ToFloat(params["start_time"], 0)
	end := ToFloat(params["end_time"], 0)
	if start < 0 {
		start = 0
	}
	if end <= 0 || end > duration {
		end = duration
	}
	if end <= start { // rentang terbalik -> pakai penuh
		start, end = 0, duration
	}

	fStart := max(0, int(math.Round(start*fps)))
	fEnd := int(math.Round(end * fps))
	if total > 0 {
		fStart = min(fStart, total-1)
		fEnd = min(fEnd, total-1)
	}
	if fEnd < fStart {
		fEnd = fStart
	}
	span := fEnd - fStart + 1

	switch ToString(params["mode"], "count") {
	case "interval":
		every := max(1, ToInt(params["every"], 10))
		var out []int
		for i := fStart; i <= fEnd && len(out) < MaxFrames; i += every {
			out = append(out, i)
		}
		return out

	case "fps":
		target := math.Max(0.01, math.Min(ToFloat(params["target_fps"], 1), fps))
		step := fps / target
		var out []int
		for cur := float64(fStart); cur <= float64(fEnd) && len(out) < MaxFrames; cur += step {
			out = append(out, int(math.Round(cur)))
		}
		return uniqSorted(out)
	}

	// default: mode "count" — sebar merata
	n := clamp(ToInt(params["count"], 50), 1, MaxFrames)
	if span > 0 {
		n = min(n, span)
	}
	if n == 1 {
		return []int{fStart}
	}
	step := float64(span-1) / float64(n-1)
	out := make([]int, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, int(math.Round(float64(fStart)+float64(i)*step)))
	}
	return uniqSorted(out)
}

func uniqSorted(a []int) []int {
	sort.Ints(a)
	out := a[:0]
	for i, v := range a {
		if i == 0 || v != a[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// FrameReader membaca frame video berurutan sebagai RGBA mentah dari ffmpeg.
type FrameReader struct {
	W, H int
	cmd  *exec.Cmd
	out  io.ReadCloser
	r    *bufio.Reader
	err  strings.Builder
}

func OpenFrames(ctx context.Context, path string, info VideoInfo, maxFrames int) (*FrameReader, error) {
	fr := &FrameReader{W: info.Width, H: info.Height}
	// scale eksplisit menjamin ukuran buffer sesuai info (mis. video dengan SAR aneh);
	// passthrough: tidak ada frame diduplikasi/dibuang, index = urutan decode.
	fr.cmd = toolCmd(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin",
		"-i", path, "-map", "0:v:0", "-an", "-sn", "-dn",
		"-fps_mode", "passthrough", "-frames:v", strconv.Itoa(maxFrames),
		"-vf", fmt.Sprintf("scale=%d:%d", fr.W, fr.H),
		"-f", "rawvideo", "-pix_fmt", "rgba", "pipe:1")
	fr.cmd.Stderr = &fr.err
	out, err := fr.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := fr.cmd.Start(); err != nil {
		return nil, errors.New("Gagal menjalankan ffmpeg. Pastikan folder ffmpeg ada di samping aplikasi.")
	}
	fr.out = out
	fr.r = bufio.NewReaderSize(out, 1<<20)
	return fr, nil
}

func (f *FrameReader) FrameSize() int { return f.W * f.H * 4 }

// Read mengisi buf dengan frame berikutnya. io.EOF kalau video habis.
func (f *FrameReader) Read(buf []byte) error {
	_, err := io.ReadFull(f.r, buf)
	if err == io.ErrUnexpectedEOF {
		return io.EOF
	}
	return err
}

// Skip melewati satu frame tanpa menyalinnya.
func (f *FrameReader) Skip() error {
	n, err := f.r.Discard(f.FrameSize())
	if err == nil {
		return nil
	}
	if n < f.FrameSize() {
		return io.EOF
	}
	return err
}

func (f *FrameReader) Close() string {
	f.out.Close()
	_ = f.cmd.Wait()
	return strings.TrimSpace(f.err.String())
}

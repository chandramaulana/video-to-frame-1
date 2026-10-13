package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
)

// Job = progress ekstraksi yang dibaca UI lewat /api/progress.
type Job struct {
	Status   string  `json:"status"`
	Progress float64 `json:"progress"`
	Message  string  `json:"message"`
	Done     int     `json:"done"`
	Total    int     `json:"total"`
	Skipped  int     `json:"skipped"`
}

type jobEntry struct {
	Job
	cancel context.CancelFunc
}

var (
	jobs   = map[string]*jobEntry{}
	jobsMu sync.Mutex
)

func setJob(pid string, fn func(j *Job)) {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	if e, ok := jobs[pid]; ok {
		fn(&e.Job)
	}
}

func GetJob(pid string) (Job, bool) {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	e, ok := jobs[pid]
	if !ok {
		return Job{}, false
	}
	return e.Job, true
}

// ClearJob menghentikan job yang sedang jalan (mis. project dihapus) dan membuangnya.
func ClearJob(pid string) {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	if e, ok := jobs[pid]; ok {
		e.cancel()
		delete(jobs, pid)
	}
}

// StartExtract menjalankan ekstraksi di goroutine terpisah. false kalau
// project ini sedang diekstrak.
func StartExtract(pid, videoFile string, params map[string]any) bool {
	jobsMu.Lock()
	if e, ok := jobs[pid]; ok && e.Status == "running" {
		jobsMu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	jobs[pid] = &jobEntry{Job: Job{Status: "running", Message: "Menyiapkan..."}, cancel: cancel}
	jobsMu.Unlock()

	go func() {
		defer cancel()
		saved, skipped, total, err := extract(ctx, pid, videoFile, params)
		if ctx.Err() != nil {
			return // dibatalkan: project sudah dihapus
		}
		if err != nil {
			log.Printf("ekstraksi %s gagal: %v", pid, err)
			_, _ = UpdateMeta(pid, func(m *Meta) {
				m.Status = "error"
				m.Error = err.Error()
			})
			setJob(pid, func(j *Job) { *j = Job{Status: "error", Message: err.Error()} })
			return
		}
		msg := fmt.Sprintf("Selesai. %d frame dihasilkan", saved)
		if skipped > 0 {
			msg += fmt.Sprintf(", %d dilewati", skipped)
		}
		setJob(pid, func(j *Job) {
			*j = Job{Status: "done", Progress: 100, Done: saved, Skipped: skipped, Total: total, Message: msg + "."}
		})
	}()
	return true
}

type encodeTask struct {
	slot  int
	index int
	img   *image.RGBA
}

func extract(ctx context.Context, pid, videoFile string, params map[string]any) (saved, skipped, total int, err error) {
	setJob(pid, func(j *Job) { j.Message = "Membaca video..." })

	info, err := ProbeVideo(videoFile)
	if err != nil {
		return
	}
	indexes := BuildIndexList(info, params)
	if len(indexes) == 0 {
		return 0, 0, 0, errors.New("Tidak ada frame yang cocok dengan parameter tersebut.")
	}
	total = len(indexes)

	// ekstraksi ulang: bersihkan hasil lama
	framesDir := ProjectPath(pid, "frames")
	_ = os.RemoveAll(framesDir)
	if err = os.MkdirAll(framesDir, 0o755); err != nil {
		return
	}

	enc := EncoderFor(ToString(params["format"], "jpg"), ToInt(params["quality"], 90))
	rmode := ToString(params["resolution"], "original")
	cw, ch := ToInt(params["custom_w"], 0), ToInt(params["custom_h"], 0)
	prefix := SafePrefix(ToString(params["prefix"], ""))
	dedup := ToBool(params["dedup"])
	dedupThr := clamp(ToInt(params["dedup_threshold"], 3), 0, 32)
	skipBlur := ToBool(params["skip_blur"])
	blurThr := ToFloat(params["blur_threshold"], 60)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	maxIdx := indexes[len(indexes)-1]
	rd, err := OpenFrames(ctx, videoFile, info, maxIdx+1)
	if err != nil {
		return
	}

	// resize + encode paralel; nomor file sudah ditentukan berurutan di loop utama
	workers := min(runtime.NumCPU(), 8)
	tasks := make(chan encodeTask, workers)
	results := make([]Frame, 0, total)
	var resMu sync.Mutex
	var written atomic.Int64
	var firstErr error
	var errOnce sync.Once
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range tasks {
				fr, err := saveFrame(framesDir, prefix, enc, rmode, cw, ch, t, info.FPS)
				if err != nil {
					errOnce.Do(func() { firstErr = err; cancel() })
					continue
				}
				resMu.Lock()
				results = append(results, fr)
				resMu.Unlock()
				written.Add(1)
			}
		}()
	}

	setJob(pid, func(j *Job) { j.Message = "Mengekstrak frame..."; j.Total = total })

	want := make(map[int]bool, total)
	for _, i := range indexes {
		want[i] = true
	}
	var lastSig uint64
	haveSig := false
	readErr := error(nil)

	// scan berurutan: lebih andal daripada seek acak pada video ter-kompresi
	for cur := 0; cur <= maxIdx && ctx.Err() == nil; cur++ {
		if !want[cur] {
			if readErr = rd.Skip(); readErr != nil {
				break
			}
			continue
		}
		buf := make([]byte, rd.FrameSize())
		if readErr = rd.Read(buf); readErr != nil {
			break
		}
		img := &image.RGBA{Pix: buf, Stride: rd.W * 4, Rect: image.Rect(0, 0, rd.W, rd.H)}

		keep := true
		if dedup {
			sig := FrameSignature(img)
			if haveSig && Hamming(sig, lastSig) <= dedupThr {
				keep = false
			} else {
				lastSig, haveSig = sig, true
			}
		}
		if keep && skipBlur && BlurScore(img) < blurThr {
			keep = false
		}

		if keep {
			select {
			case tasks <- encodeTask{slot: saved, index: cur, img: img}:
			case <-ctx.Done():
			}
			saved++
		} else {
			skipped++
		}

		processed := saved + skipped
		if processed%5 == 0 || processed == total {
			done := int(written.Load())
			setJob(pid, func(j *Job) {
				j.Done, j.Skipped = done, skipped
				j.Progress = round(float64(processed)/float64(total)*100, 1)
				j.Message = fmt.Sprintf("Mengekstrak... %d tersimpan / %d diproses", done, processed)
			})
		}
	}
	close(tasks)
	wg.Wait()
	stderr := rd.Close()

	if ctx.Err() != nil && firstErr == nil {
		return 0, 0, 0, ctx.Err()
	}
	if firstErr != nil {
		return 0, 0, 0, fmt.Errorf("Gagal menyimpan frame: %v", firstErr)
	}
	if readErr != nil && readErr != io.EOF {
		return 0, 0, 0, readErr
	}
	if saved == 0 {
		if stderr != "" && skipped == 0 {
			return 0, 0, 0, fmt.Errorf("ffmpeg gagal membaca video: %s", stderr)
		}
		return 0, 0, 0, errors.New("Tidak ada frame tersimpan. Longgarkan filter blur/duplikat.")
	}

	// worker selesai tidak berurutan; index frame naik sejalan dengan nomor file
	frames := results
	sort.Slice(frames, func(i, j int) bool { return frames[i].Index < frames[j].Index })

	_, err = UpdateMeta(pid, func(m *Meta) {
		m.ID = pid
		m.VideoInfo = info
		m.Params = params
		m.Frames = frames
		m.FrameCount = len(frames)
		m.Skipped = skipped
		m.ExtractedAt = NowISO()
		m.Status = "ready"
		m.Error = ""
		if m.CreatedAt == "" {
			m.CreatedAt = m.ExtractedAt
		}
	})
	InvalidateZip(pid)
	return len(frames), skipped, total, err
}

func saveFrame(dir, prefix string, enc Encoder, rmode string, cw, ch int, t encodeTask, fps float64) (Frame, error) {
	out := ResizeFrame(t.img, rmode, cw, ch)
	name := fmt.Sprintf("%s_%06d%s", prefix, t.slot, enc.Ext)
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		return Frame{}, err
	}
	bw := bufio.NewWriterSize(f, 256<<10)
	err = enc.Encode(bw, out)
	if err == nil {
		err = bw.Flush()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Frame{}, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return Frame{}, err
	}
	return Frame{
		File: name, Index: t.index, Time: round(float64(t.index)/fps, 3),
		W: out.Rect.Dx(), H: out.Rect.Dy(), Size: st.Size(),
	}, nil
}

// Package web berisi halaman + API HTTP. Template & aset statis di-embed ke
// dalam exe, jadi aplikasi cukup satu file.
package web

import (
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"videotoframe/internal/core"
)

//go:embed static templates_go
var assets embed.FS

// AppID dipakai /api/ping supaya instance kedua bisa mengenali instance pertama.
const AppID = "video-to-frame"

var pages = map[string]*template.Template{}

func init() {
	for _, p := range []string{"projects", "new", "review"} {
		pages[p] = template.Must(template.ParseFS(assets, "templates_go/base.html", "templates_go/"+p+".html"))
	}
}

// Handler membangun router lengkap.
func Handler() http.Handler {
	mux := http.NewServeMux()

	static, _ := fs.Sub(assets, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", noCache(http.FileServerFS(static))))

	// ---- halaman ----
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		render(w, "projects", map[string]any{"Active": "projects"})
	})
	mux.HandleFunc("GET /new", func(w http.ResponseWriter, r *http.Request) {
		render(w, "new", map[string]any{"Active": "new"})
	})
	mux.HandleFunc("GET /project/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		m := core.ReadMeta(pid)
		if m == nil {
			http.Error(w, "Project tidak ditemukan", http.StatusNotFound)
			return
		}
		render(w, "review", map[string]any{"Active": "projects", "Project": m})
	}))

	// ---- project ----
	mux.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]string{"app": AppID})
	})
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, core.ListProjects())
	})
	mux.HandleFunc("POST /api/upload", apiUpload)
	mux.HandleFunc("GET /api/project/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		m := core.ReadMeta(pid)
		if m == nil {
			jsonErr(w, 404, "Project tidak ditemukan.")
			return
		}
		writeJSON(w, 200, m)
	}))
	mux.HandleFunc("DELETE /api/project/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		core.ClearJob(pid)
		if !core.DeleteProject(pid) {
			jsonErr(w, 404, "Project tidak ditemukan.")
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	}))
	mux.HandleFunc("POST /api/project/{pid}/rename", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		var body struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		name := strings.TrimSpace(body.Name)
		if name == "" {
			jsonErr(w, 400, "Nama tidak boleh kosong.")
			return
		}
		if rs := []rune(name); len(rs) > 120 {
			name = string(rs[:120])
		}
		if _, err := core.UpdateMeta(pid, func(m *core.Meta) { m.Name = name }); err != nil {
			jsonErr(w, 404, err.Error())
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name})
	}))

	// ---- ekstraksi ----
	mux.HandleFunc("POST /api/extract/{pid}", withPid(apiExtract))
	mux.HandleFunc("GET /api/progress/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		if job, ok := core.GetJob(pid); ok {
			writeJSON(w, 200, job)
			return
		}
		// tidak ada job di memori (mis. app baru dibuka ulang) — pakai status dari meta
		if m := core.ReadMeta(pid); m != nil && m.Status == "ready" {
			n := len(m.Frames)
			writeJSON(w, 200, core.Job{Status: "done", Progress: 100, Message: "Selesai.", Done: n, Total: n})
			return
		}
		writeJSON(w, 200, core.Job{Status: "idle"})
	}))

	// ---- frame ----
	mux.HandleFunc("DELETE /api/project/{pid}/frames", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		var body struct{ Files []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Files) == 0 {
			jsonErr(w, 400, "Tidak ada frame yang dipilih.")
			return
		}
		res, err := core.DeleteFrames(pid, body.Files)
		if err != nil {
			jsonErr(w, 404, err.Error())
			return
		}
		writeJSON(w, 200, res)
	}))
	mux.HandleFunc("GET /frames/{pid}/{fname...}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		fname := r.PathValue("fname")
		if strings.Contains(fname, "..") || strings.ContainsAny(fname, `/\:`) {
			http.Error(w, "bad request", 400)
			return
		}
		serveFile(w, r, core.ProjectPath(pid, "frames", fname))
	}))
	mux.HandleFunc("GET /video/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		m := core.ReadMeta(pid)
		if m == nil {
			http.NotFound(w, r)
			return
		}
		serveFile(w, r, core.ProjectPath(pid, filepath.Base(m.VideoFile)))
	}))
	mux.HandleFunc("GET /api/download/{pid}", withPid(func(w http.ResponseWriter, r *http.Request, pid string) {
		zpath, name, err := core.BuildZip(pid)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		serveFile(w, r, zpath)
	}))

	return mux
}

func apiUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, core.MaxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		jsonErr(w, 400, "File video tidak ditemukan.")
		return
	}

	// streaming langsung ke disk — video besar tidak ditampung di memori
	var pid, pdir, vpath, filename, name string
	cleanup := func() {
		if pdir != "" {
			os.RemoveAll(pdir)
		}
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			cleanup()
			jsonErr(w, 400, "Upload terputus: "+err.Error())
			return
		}
		switch part.FormName() {
		case "name":
			b, _ := io.ReadAll(io.LimitReader(part, 4096))
			name = strings.TrimSpace(string(b))
		case "video":
			if vpath != "" {
				continue
			}
			filename = filepath.Base(part.FileName())
			if filename == "" || filename == "." {
				jsonErr(w, 400, "Nama file kosong.")
				return
			}
			ext := strings.ToLower(filepath.Ext(filename))
			if !core.AllowedExt[ext] {
				jsonErr(w, 400, "Format tidak didukung: "+ext)
				return
			}
			pid = core.NewProjectID(filename)
			pdir = core.ProjectDir(pid)
			if err := os.MkdirAll(pdir, 0o755); err != nil {
				jsonErr(w, 500, err.Error())
				return
			}
			vpath = filepath.Join(pdir, "source"+ext)
			if err := saveTo(vpath, part); err != nil {
				cleanup()
				var mbe *http.MaxBytesError
				if errors.As(err, &mbe) {
					jsonErr(w, 413, "File terlalu besar (maks 8 GB).")
				} else {
					jsonErr(w, 400, "Gagal menyimpan video: "+err.Error())
				}
				return
			}
		}
		part.Close()
	}
	if vpath == "" {
		jsonErr(w, 400, "File video tidak ditemukan.")
		return
	}

	info, err := core.ProbeVideo(vpath)
	if err != nil {
		cleanup()
		jsonErr(w, 400, err.Error())
		return
	}
	st, _ := os.Stat(vpath)
	if name == "" {
		name = strings.TrimSuffix(filename, filepath.Ext(filename))
	}
	m := &core.Meta{
		ID: pid, Name: name, OriginalFilename: filename,
		VideoFile: filepath.Base(vpath), VideoSize: st.Size(),
		VideoSizeH: core.HumanSize(float64(st.Size())), VideoInfo: info,
		CreatedAt: core.NowISO(), Status: "uploaded", Frames: []core.Frame{},
	}
	if err := core.WriteMeta(pid, m); err != nil {
		cleanup()
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"id": pid, "meta": m})
}

func apiExtract(w http.ResponseWriter, r *http.Request, pid string) {
	m := core.ReadMeta(pid)
	if m == nil {
		jsonErr(w, 404, "Project tidak ditemukan.")
		return
	}
	vpath := core.ProjectPath(pid, filepath.Base(m.VideoFile))
	if _, err := os.Stat(vpath); err != nil {
		jsonErr(w, 404, "File video sumber hilang.")
		return
	}
	params := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&params)

	if job, ok := core.GetJob(pid); ok && job.Status == "running" {
		jsonErr(w, 409, "Ekstraksi sedang berjalan.")
		return
	}
	if _, err := core.UpdateMeta(pid, func(m *core.Meta) {
		m.Status = "processing"
		m.Params = params
	}); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if !core.StartExtract(pid, vpath, params) {
		jsonErr(w, 409, "Ekstraksi sedang berjalan.")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------------------------------------------------------------------------

func withPid(h func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pid := r.PathValue("pid")
		if !core.IsValidPid(pid) {
			jsonErr(w, 400, "Project id tidak valid")
			return
		}
		h(w, r, pid)
	}
}

func render(w http.ResponseWriter, page string, data map[string]any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages[page].ExecuteTemplate(w, "base.html", data); err != nil {
		log.Printf("render %s: %v", page, err)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func serveFile(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	// ServeContent menangani Range (seek video) dan If-Modified-Since
	http.ServeContent(w, r, st.Name(), st.ModTime(), f)
}

func saveTo(path string, r io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = io.CopyBuffer(f, r, make([]byte, 1<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// noCache memastikan JS/CSS terbaru terpakai setelah update aplikasi.
func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		h.ServeHTTP(w, r)
	})
}

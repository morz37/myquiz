package web

import (
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// fileSet is a precomputed index of files in the export, so route resolution
// does not probe the (embedded) filesystem on every request.
type fileSet map[string]struct{}

func indexFiles(assets fs.FS) fileSet {
	files := fileSet{}
	_ = fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files[path.Clean(p)] = struct{}{}
		return nil
	})
	return files
}

// Handler serves the exported frontend. Dynamic page routes (/r/<code>,
// /rooms/<code>[...], /quizzes/<id>) have a single placeholder file in the
// export and are resolved here for any value; the client reads the real
// parameter from the URL. Unknown paths serve the exported 404 page.
func Handler(assets fs.FS) http.Handler {
	files := indexFiles(assets)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name, ok := resolve(files, r.URL.Path)
		if !ok {
			writeAsset(w, assets, "404.html", http.StatusNotFound)
			return
		}
		writeAsset(w, assets, name, http.StatusOK)
	})
}

// resolve maps a request path to a file in the export, accounting for the
// dynamic-route placeholders.
func resolve(files fileSet, urlPath string) (string, bool) {
	clean := strings.TrimPrefix(path.Clean("/"+urlPath), "/")
	if clean == "" {
		clean = "index.html"
	}

	var candidates []string
	switch path.Ext(clean) {
	case "":
		mapped := dynamic(clean)
		candidates = []string{
			clean + ".html", mapped + ".html",
			clean + "/index.html", mapped + "/index.html",
			clean,
		}
	case ".txt":
		base := strings.TrimSuffix(clean, ".txt")
		candidates = []string{clean, dynamic(base) + ".txt"}
	default:
		candidates = []string{clean}
	}

	for _, c := range candidates {
		if c != "" {
			if _, ok := files[c]; ok {
				return c, true
			}
		}
	}
	return "", false
}

// dynamic replaces the value of a leading dynamic segment (r, rooms, quizzes)
// with the placeholder name used at export time.
func dynamic(clean string) string {
	segs := strings.Split(strings.TrimSuffix(clean, ".txt"), "/")
	if len(segs) >= 2 {
		switch segs[0] {
		case "r", "rooms", "quizzes":
			segs[1] = "_"
		}
	}
	return strings.Join(segs, "/")
}

func writeAsset(w http.ResponseWriter, assets fs.FS, name string, status int) {
	f, err := assets.Open(name)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	defer f.Close()

	if ctype := mime.TypeByExtension(path.Ext(name)); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	if strings.HasPrefix(name, "_next/static/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(status)
	_, _ = io.Copy(w, f)
}

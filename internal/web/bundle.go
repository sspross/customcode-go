package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

const (
	StaticPrefix          = "/static/"
	BuildTag              = "spa"
	viteManifestName      = "manifest.json"
	entryName             = "main.tsx"
	immutableCacheControl = "public, max-age=31536000, immutable"
	revalidatedCache      = "no-cache"
	fallbackContentType   = "application/octet-stream"
)

var (
	ErrNoEntry        = errors.New("the Vite manifest has no " + entryName + " entry")
	ErrFileNotInBuild = errors.New("the Vite manifest names a file the build lacks")
)

var contentTypes = map[string]string{
	".js":          "text/javascript; charset=utf-8",
	".css":         "text/css; charset=utf-8",
	".json":        "application/json",
	".map":         "application/json",
	".webmanifest": "application/manifest+json",
	".svg":         "image/svg+xml",
	".png":         "image/png",
	".ico":         "image/x-icon",
	".wasm":        "application/wasm",
	".woff2":       "font/woff2",
	".txt":         "text/plain; charset=utf-8",
}

type staticFile struct {
	content      []byte
	contentType  string
	cacheControl string
	entityTag    string
}

type Bundle struct {
	built       bool
	files       map[string]staticFile
	scripts     []string
	stylesheets []string
}

type viteChunk struct {
	File   string   `json:"file"`
	CSS    []string `json:"css"`
	Assets []string `json:"assets"`
}

func Unbuilt() *Bundle {
	return &Bundle{}
}

var embedded = sync.OnceValues(func() (*Bundle, error) {
	build, built, err := embeddedBuild()
	if err != nil {
		return nil, fmt.Errorf("embedded SPA: %w", err)
	}
	if !built {
		return Unbuilt(), nil
	}
	bundle, err := Load(build)
	if err != nil {
		return nil, fmt.Errorf("embedded SPA: %w", err)
	}
	return bundle, nil
})

func Embedded() (*Bundle, error) {
	return embedded()
}

func Load(build fs.FS) (*Bundle, error) {
	manifestText, err := fs.ReadFile(build, viteManifestName)
	if err != nil {
		return nil, fmt.Errorf("read the Vite manifest: %w", err)
	}
	var chunks map[string]viteChunk
	if err := json.Unmarshal(manifestText, &chunks); err != nil {
		return nil, fmt.Errorf("parse the Vite manifest: %w", err)
	}
	entry, found := chunks[entryName]
	if !found || entry.File == "" {
		return nil, ErrNoEntry
	}
	hashed := map[string]bool{}
	for _, chunk := range chunks {
		hashed[chunk.File] = true
		for _, name := range chunk.CSS {
			hashed[name] = true
		}
		for _, name := range chunk.Assets {
			hashed[name] = true
		}
	}
	bundle := &Bundle{built: true, files: map[string]staticFile{}}
	err = fs.WalkDir(build, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || name == viteManifestName {
			return nil
		}
		content, err := fs.ReadFile(build, name)
		if err != nil {
			return err
		}
		bundle.files[name] = newStaticFile(name, content, hashed[name])
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the build: %w", err)
	}
	for name := range hashed {
		if _, found := bundle.files[name]; !found {
			return nil, fmt.Errorf("%w: %s", ErrFileNotInBuild, name)
		}
	}
	bundle.scripts = []string{StaticPrefix + entry.File}
	for _, name := range entry.CSS {
		bundle.stylesheets = append(bundle.stylesheets, StaticPrefix+name)
	}
	return bundle, nil
}

func newStaticFile(name string, content []byte, hashed bool) staticFile {
	contentType, known := contentTypes[strings.ToLower(path.Ext(name))]
	if !known {
		contentType = fallbackContentType
	}
	sum := sha256.Sum256(content)
	file := staticFile{
		content:      content,
		contentType:  contentType,
		cacheControl: revalidatedCache,
		entityTag:    `"` + hex.EncodeToString(sum[:16]) + `"`,
	}
	if hashed {
		file.cacheControl = immutableCacheControl
	}
	return file
}

func (b *Bundle) IsBuilt() bool {
	return b != nil && b.built
}

func (b *Bundle) Scripts() []string {
	if b == nil {
		return nil
	}
	return b.scripts
}

func (b *Bundle) Stylesheets() []string {
	if b == nil {
		return nil
	}
	return b.stylesheets
}

func (b *Bundle) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	name, underPrefix := strings.CutPrefix(request.URL.Path, StaticPrefix)
	if b == nil || !underPrefix {
		http.NotFound(writer, request)
		return
	}
	file, found := b.files[name]
	if !found {
		http.NotFound(writer, request)
		return
	}
	headers := writer.Header()
	headers.Set("Content-Type", file.contentType)
	headers.Set("Cache-Control", file.cacheControl)
	headers.Set("ETag", file.entityTag)
	headers.Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(writer, request, name, time.Time{}, bytes.NewReader(file.content))
}

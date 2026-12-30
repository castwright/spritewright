package pack

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
)

// DefaultID is the id of the pack spritewright ships with.
const DefaultID = "default"

// Registry holds the packs spritewright can draw from, by id.
type Registry struct {
	mu    sync.RWMutex
	packs map[string]*Pack
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{packs: map[string]*Pack{}} }

// Add checks the pack in dir and adds it as id when it has no errors. It
// returns the report either way. A pack with the same id is replaced, so a
// folder can override the built-in default.
func (r *Registry) Add(id string, dir fs.FS) Report {
	rep := Check(dir)
	if !ValidID(id) {
		rep.errorf("pack folder %q must be lowercase letters, digits and dashes", id)
	}
	if !rep.OK() {
		return rep
	}
	r.mu.Lock()
	r.packs[id] = newPack(id, rep.Manifest, dir)
	r.mu.Unlock()
	return rep
}

// LoadDir adds every pack folder in dir (the packs/ folder next to the
// binary). It calls report for each folder it tried.
func (r *Registry) LoadDir(dir fs.FS, report func(id string, rep Report)) error {
	entries, err := fs.ReadDir(dir, ".")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		sub, err := fs.Sub(dir, e.Name())
		if err != nil {
			continue
		}
		rep := r.Add(e.Name(), sub)
		if report != nil {
			report(e.Name(), rep)
		}
	}
	return nil
}

// Get returns the pack with id, or nil.
func (r *Registry) Get(id string) *Pack {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.packs[id]
}

// IDs lists the packs, sorted.
func (r *Registry) IDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.packs))
	for id := range r.packs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// WriteHashes writes a line for every file the packs are made of. The lines
// change when an open overlay page would need to load a pack again. Other
// files in a pack's folder don't count: nothing's served from them.
func (r *Registry) WriteHashes(w io.Writer) error {
	for _, id := range r.IDs() {
		p := r.Get(id)
		files := []string{ManifestName}
		for _, a := range p.Manifest.Avatars {
			if p.Base(a.ID) == a.ID { // a recoloured sheet is all in the manifest
				files = append(files, a.Sheet)
			}
		}
		for _, name := range files {
			b, err := fs.ReadFile(p.Files, name)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "%s %q %x\n", id, name, sha256.Sum256(b)); err != nil {
				return err
			}
		}
	}
	return nil
}

// ServeHTTP serves /packs/<id>/pack.json and /packs/<id>/<sheet> for the
// overlay. Only the manifest and the sheets it names are served: nothing
// else in a pack folder leaves the machine by accident.
func (r *Registry) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	rest := strings.TrimPrefix(req.URL.Path, "/packs/")
	id, file, ok := strings.Cut(rest, "/")
	p := r.Get(id)
	if !ok || p == nil || !p.serves(file) {
		http.NotFound(w, req)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	if file == ManifestName { // as loaded, with the palettes made into avatars
		w.Header().Set("Content-Type", "application/json")
		m := p.Manifest
		m.Avatars = slices.Clone(m.Avatars)
		for i := range m.Avatars {
			m.Avatars[i].Head = nil // the hats are drawn here, not on the page
		}
		_ = json.NewEncoder(w).Encode(m)
		return
	}
	http.ServeFileFS(w, req, p.Files, file)
}

// HasSheet reports whether file is one of the avatars' sheets, in a hat or not.
func (p *Pack) HasSheet(file string) bool {
	_, ok := p.sheetOf(file)
	return ok && path.Clean(file) == file
}

func (p *Pack) serves(file string) bool {
	if file == ManifestName {
		return true
	}
	return p.HasSheet(file)
}

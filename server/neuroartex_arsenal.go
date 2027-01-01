package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const arsenalMaxArtifactBytes = 20 << 20

type customArtifact struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Type        string   `json:"type"`
	Platform    string   `json:"platform"`
	Arch        string   `json:"arch,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Mitre       []string `json:"mitre,omitempty"`
	Filename    string   `json:"filename"`
	SHA256      string   `json:"sha256"`
	Size        int      `json:"size"`
	Source      string   `json:"source"`
	CreatedAt   int64    `json:"created_at"`
}

type arsenalStore struct {
	Artifacts []customArtifact `json:"artifacts"`
}

func (s *Server) arsenalDir() string {
	if p := strings.TrimSpace(os.Getenv("ARTEX_ARSENAL_DIR")); p != "" {
		return p
	}
	return filepath.Join(filepath.Dir(s.c2ConfigPath()), "arsenal")
}

func (s *Server) arsenalPaths() (dir, metaPath, blobsDir string) {
	dir = s.arsenalDir()
	return dir, filepath.Join(dir, "artifacts.json"), filepath.Join(dir, "blobs")
}

func (s *Server) loadArsenalLocked() (*arsenalStore, error) {
	dir, metaPath, blobsDir := s.arsenalPaths()
	for _, d := range []string{dir, blobsDir} {
		if err := os.MkdirAll(d, 0700); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		if os.IsNotExist(err) {
			return &arsenalStore{Artifacts: []customArtifact{}}, nil
		}
		return nil, err
	}
	st := &arsenalStore{Artifacts: []customArtifact{}}
	if len(data) > 0 {
		if err := json.Unmarshal(data, st); err != nil {
			return nil, fmt.Errorf("arsenal metadata: %w", err)
		}
	}
	if st.Artifacts == nil {
		st.Artifacts = []customArtifact{}
	}
	return st, nil
}

func (s *Server) saveArsenalLocked(st *arsenalStore) error {
	_, metaPath, _ := s.arsenalPaths()
	return writeJSONAtomic(metaPath, st)
}

func (s *Server) arsenalBlobPath(id string) string {
	_, _, blobsDir := s.arsenalPaths()
	return filepath.Join(blobsDir, id+".bin")
}

func cleanStringList(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func (s *Server) nxListArsenal(w http.ResponseWriter, r *http.Request) {
	s.arsenalMu.Lock()
	defer s.arsenalMu.Unlock()
	st, err := s.loadArsenalLocked()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items := append([]customArtifact(nil), st.Artifacts...)
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt > items[j].CreatedAt })
	writeJSON(w, 200, map[string]any{"artifacts": items})
}

func (s *Server) nxUploadArsenal(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string   `json:"name"`
		Type        string   `json:"type"`
		Platform    string   `json:"platform"`
		Arch        string   `json:"arch"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		Mitre       []string `json:"mitre"`
		Filename    string   `json:"filename"`
		Source      string   `json:"source"`
		ContentB64  string   `json:"content_base64"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, nativeC2MaxBody)).Decode(&body); err != nil {
		writeErr(w, 400, "invalid JSON or artifact too large")
		return
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(body.ContentB64))
	if err != nil {
		writeErr(w, 400, "content_base64 is invalid")
		return
	}
	if len(decoded) == 0 {
		writeErr(w, 400, "artifact content is empty")
		return
	}
	if len(decoded) > arsenalMaxArtifactBytes {
		writeErr(w, 413, "artifact exceeds 20 MiB")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = strings.TrimSpace(body.Filename)
	}
	if name == "" {
		writeErr(w, 400, "name or filename is required")
		return
	}
	filename := filepath.Base(strings.TrimSpace(body.Filename))
	if filename == "" || filename == "." || filename == "/" {
		filename = filepath.Base(name)
	}
	body.Type = strings.TrimSpace(body.Type)
	if body.Type == "" {
		body.Type = "payload"
	}
	body.Platform = strings.TrimSpace(body.Platform)
	if body.Platform == "" {
		body.Platform = "multi"
	}
	body.Source = strings.TrimSpace(body.Source)
	if body.Source == "" {
		body.Source = "upload"
	}
	sum := sha256.Sum256(decoded)
	art := customArtifact{
		ID:          nativeRandom("a_", 8),
		Name:        truncateNativeField(name, 255),
		Type:        truncateNativeField(body.Type, 64),
		Platform:    truncateNativeField(body.Platform, 64),
		Arch:        truncateNativeField(strings.TrimSpace(body.Arch), 64),
		Description: truncateNativeField(strings.TrimSpace(body.Description), 4000),
		Tags:        cleanStringList(body.Tags),
		Mitre:       cleanStringList(body.Mitre),
		Filename:    truncateNativeField(filename, 255),
		SHA256:      hex.EncodeToString(sum[:]),
		Size:        len(decoded),
		Source:      truncateNativeField(body.Source, 64),
		CreatedAt:   time.Now().Unix(),
	}
	s.arsenalMu.Lock()
	defer s.arsenalMu.Unlock()
	st, err := s.loadArsenalLocked()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := os.WriteFile(s.arsenalBlobPath(art.ID), decoded, 0600); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	st.Artifacts = append(st.Artifacts, art)
	if err := s.saveArsenalLocked(st); err != nil {
		_ = os.Remove(s.arsenalBlobPath(art.ID))
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "artifact": art})
}

func (s *Server) nxDownloadArsenal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.arsenalMu.Lock()
	st, err := s.loadArsenalLocked()
	if err != nil {
		s.arsenalMu.Unlock()
		writeErr(w, 500, err.Error())
		return
	}
	var found *customArtifact
	for i := range st.Artifacts {
		if st.Artifacts[i].ID == id {
			cp := st.Artifacts[i]
			found = &cp
			break
		}
	}
	s.arsenalMu.Unlock()
	if found == nil {
		writeErr(w, 404, "artifact not found")
		return
	}
	data, err := os.ReadFile(s.arsenalBlobPath(id))
	if err != nil {
		writeErr(w, 404, "artifact blob not found")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", found.Filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(200)
	_, _ = w.Write(data)
}

func (s *Server) nxDeleteArsenal(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.arsenalMu.Lock()
	defer s.arsenalMu.Unlock()
	st, err := s.loadArsenalLocked()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	out := make([]customArtifact, 0, len(st.Artifacts))
	found := false
	for _, a := range st.Artifacts {
		if a.ID == id {
			found = true
			continue
		}
		out = append(out, a)
	}
	if !found {
		writeErr(w, 404, "artifact not found")
		return
	}
	st.Artifacts = out
	_ = os.Remove(s.arsenalBlobPath(id))
	if err := s.saveArsenalLocked(st); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// nxListChains exposes the real chain skills shipped with NeuroArtex so the
// Attack Chains UI is driven by the skill library rather than static data.
func (s *Server) nxListChains(w http.ResponseWriter, r *http.Request) {
	type chainItem struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Source      string `json:"source,omitempty"`
		Triggers    string `json:"triggers,omitempty"`
		Chains      string `json:"chains,omitempty"`
		Steps       int    `json:"steps"`
		Dir         string `json:"dir"`
	}
	items := []chainItem{}
	entries, err := os.ReadDir(s.skillDir)
	if err != nil {
		writeJSON(w, 200, map[string]any{"chains": items})
		return
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "chain-") && name != "finding-chainer" && !strings.Contains(name, "chain") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.skillDir, name, "SKILL.md"))
		if err != nil {
			continue
		}
		raw := string(data)
		if !strings.HasPrefix(raw, "---") {
			continue
		}
		parts := strings.SplitN(raw, "---", 3)
		if len(parts) < 3 {
			continue
		}
		var fm map[string]any
		if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
			continue
		}
		category, _ := fm["category"].(string)
		if !strings.HasPrefix(name, "chain-") && category != "chains" && !strings.Contains(name, "chain") {
			continue
		}
		steps := 0
		for _, line := range strings.Split(parts[2], "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "### Stage") || strings.HasPrefix(trimmed, "### Step") ||
				strings.HasPrefix(trimmed, "## Stage") || strings.HasPrefix(trimmed, "## Step") ||
				strings.HasPrefix(trimmed, "### ") && strings.Contains(strings.ToLower(trimmed), "stage") {
				steps++
			}
		}
		str := func(k string) string {
			if v, ok := fm[k].(string); ok {
				return v
			}
			return ""
		}
		desc := str("description")
		if desc == "" {
			desc = str("when_to_use")
		}
		items = append(items, chainItem{
			Name:        name,
			Description: desc,
			Category:    category,
			Source:      str("source"),
			Triggers:    str("triggers"),
			Chains:      str("chains"),
			Steps:       steps,
			Dir:         filepath.ToSlash(name),
		})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	writeJSON(w, 200, map[string]any{"chains": items})
}

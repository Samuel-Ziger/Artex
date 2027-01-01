package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func setupNativeC2Test(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "c2", "c2-config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := `{"default":"native","adapters":{"native":{"kind":"native","enabled":true}}}`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_C2_CONFIG", cfgPath)
	t.Setenv("ARTEX_C2_NATIVE_DIR", "")
	t.Setenv("ARTEX_ARSENAL_DIR", "")
	s := &Server{skillDir: filepath.Join(dir, "skills")}
	if err := s.ensureNativeState(); err != nil {
		t.Fatal(err)
	}
	return s, cfgPath
}

func TestNativeBeaconProfileEnrollCheckinResult(t *testing.T) {
	s, _ := setupNativeC2Test(t)

	// Create a listener profile through the real API handler.
	profileBody := `{"name":"field","protocol":"http","host":"127.0.0.1","port":8080,"sleep":2,"jitter":5}`
	req := httptest.NewRequest("POST", "/api/neuroartex/c2/native/profiles", bytes.NewBufferString(profileBody))
	req.SetPathValue("name", "native")
	rec := httptest.NewRecorder()
	s.nxSaveNativeProfile(rec, req)
	if rec.Code != 200 {
		t.Fatalf("save profile: %d %s", rec.Code, rec.Body.String())
	}
	var profileResp struct {
		Profile struct {
			ID        string `json:"id"`
			BeaconKey string `json:"beacon_key"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &profileResp); err != nil {
		t.Fatal(err)
	}
	if profileResp.Profile.ID == "" || profileResp.Profile.BeaconKey == "" {
		t.Fatalf("profile missing id/key: %s", rec.Body.String())
	}

	// A beacon enrolls with the profile key.
	enrollBody := `{"profile_id":"` + profileResp.Profile.ID + `","hostname":"victim","username":"alice","ip":"10.0.0.5","os":"linux","arch":"x86_64","pid":42,"integrity":"medium"}`
	req = httptest.NewRequest("POST", "/api/neuroartex/beacon/enroll", bytes.NewBufferString(enrollBody))
	req.Header.Set("Authorization", "Bearer "+profileResp.Profile.BeaconKey)
	rec = httptest.NewRecorder()
	s.nxBeaconEnroll(rec, req)
	if rec.Code != 200 {
		t.Fatalf("enroll: %d %s", rec.Code, rec.Body.String())
	}
	var enroll struct {
		SessionID    string `json:"session_id"`
		SessionToken string `json:"session_token"`
		Sleep        int    `json:"sleep"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &enroll); err != nil {
		t.Fatal(err)
	}
	if enroll.SessionID == "" || enroll.SessionToken == "" || enroll.Sleep != 2 {
		t.Fatalf("bad enroll response: %s", rec.Body.String())
	}

	// Wrong key must be rejected.
	req = httptest.NewRequest("POST", "/api/neuroartex/beacon/enroll", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer wrong")
	rec = httptest.NewRecorder()
	s.nxBeaconEnroll(rec, req)
	if rec.Code != 401 {
		t.Fatalf("wrong key status = %d, want 401", rec.Code)
	}

	// Queue a real command task and verify the beacon receives it on checkin.
	task, err := s.nativeQueueTask("execute", enroll.SessionID, "whoami", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("POST", "/api/neuroartex/beacon/"+enroll.SessionID+"/checkin", bytes.NewBufferString(`{"hostname":"victim"}`))
	req.SetPathValue("session", enroll.SessionID)
	req.Header.Set("Authorization", "Bearer "+enroll.SessionToken)
	rec = httptest.NewRecorder()
	s.nxBeaconCheckin(rec, req)
	if rec.Code != 200 {
		t.Fatalf("checkin: %d %s", rec.Code, rec.Body.String())
	}
	var checkin struct {
		Tasks []nativeWireTask `json:"tasks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &checkin); err != nil {
		t.Fatal(err)
	}
	if len(checkin.Tasks) != 1 || checkin.Tasks[0].ID != task.ID || checkin.Tasks[0].Command != "whoami" {
		t.Fatalf("unexpected dispatched tasks: %+v", checkin.Tasks)
	}

	// Second checkin must not redispatch a fresh inflight task.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/neuroartex/beacon/"+enroll.SessionID+"/checkin", bytes.NewBufferString(`{}`))
	req.SetPathValue("session", enroll.SessionID)
	req.Header.Set("Authorization", "Bearer "+enroll.SessionToken)
	s.nxBeaconCheckin(rec, req)
	if err := json.Unmarshal(rec.Body.Bytes(), &checkin); err != nil {
		t.Fatal(err)
	}
	if len(checkin.Tasks) != 0 {
		t.Fatalf("fresh inflight task redispatched: %+v", checkin.Tasks)
	}

	// Report the result back.
	resultBody := `{"task_id":"` + task.ID + `","ok":true,"output":"alice\n","exit_code":0}`
	req = httptest.NewRequest("POST", "/api/neuroartex/beacon/"+enroll.SessionID+"/result", bytes.NewBufferString(resultBody))
	req.SetPathValue("session", enroll.SessionID)
	req.Header.Set("Authorization", "Bearer "+enroll.SessionToken)
	rec = httptest.NewRecorder()
	s.nxBeaconResult(rec, req)
	if rec.Code != 200 {
		t.Fatalf("result: %d %s", rec.Code, rec.Body.String())
	}
	finalTask, err := s.nativeTaskByID(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if finalTask.Status != "completed" || finalTask.Output != "alice\n" {
		t.Fatalf("task not completed with output: %+v", finalTask)
	}

	// Sessions list exposes the active session and never its token hash.
	sessions, err := s.nativeSessionsList()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0]["id"] != enroll.SessionID || sessions[0]["hostname"] != "victim" {
		t.Fatalf("unexpected sessions: %+v", sessions)
	}
	if _, leaked := sessions[0]["token_hash"]; leaked {
		t.Fatal("token hash leaked in sessions response")
	}
}

func TestCustomArsenalRoundTrip(t *testing.T) {
	s, _ := setupNativeC2Test(t)
	raw := []byte("MZ-custom-beacon-bytes")
	body, _ := json.Marshal(map[string]any{
		"name":           "my-beacon.exe",
		"type":           "implant",
		"platform":       "windows",
		"arch":           "x64",
		"description":    "custom beacon",
		"tags":           []string{"c2", "custom"},
		"mitre":          []string{"T1071.001"},
		"filename":       "my-beacon.exe",
		"content_base64": base64.StdEncoding.EncodeToString(raw),
	})
	req := httptest.NewRequest("POST", "/api/neuroartex/arsenal", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	s.nxUploadArsenal(rec, req)
	if rec.Code != 200 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var up struct {
		Artifact customArtifact `json:"artifact"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	if up.Artifact.ID == "" || up.Artifact.Size != len(raw) || up.Artifact.SHA256 == "" {
		t.Fatalf("bad artifact: %+v", up.Artifact)
	}

	rec = httptest.NewRecorder()
	s.nxListArsenal(rec, httptest.NewRequest("GET", "/api/neuroartex/arsenal", nil))
	var list struct {
		Artifacts []customArtifact `json:"artifacts"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Artifacts) != 1 || list.Artifacts[0].Name != "my-beacon.exe" {
		t.Fatalf("unexpected list: %+v", list.Artifacts)
	}

	req = httptest.NewRequest("GET", "/api/neuroartex/arsenal/"+up.Artifact.ID+"/download", nil)
	req.SetPathValue("id", up.Artifact.ID)
	rec = httptest.NewRecorder()
	s.nxDownloadArsenal(rec, req)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), raw) {
		t.Fatalf("download mismatch: %d %q", rec.Code, rec.Body.Bytes())
	}

	req = httptest.NewRequest("DELETE", "/api/neuroartex/arsenal/"+up.Artifact.ID, nil)
	req.SetPathValue("id", up.Artifact.ID)
	rec = httptest.NewRecorder()
	s.nxDeleteArsenal(rec, req)
	if rec.Code != 200 {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(s.arsenalBlobPath(up.Artifact.ID)); !os.IsNotExist(err) {
		t.Fatalf("artifact blob still exists after delete")
	}
}

func TestNativeBeaconRouteIsPublicButC2AdminIsNot(t *testing.T) {
	s := &Server{jwtKey: []byte("0123456789abcdef0123456789abcdef"), m: &Manager{dir: t.TempDir()}}
	mux := s.apiRoutes()
	if p := mux.perms["POST /api/neuroartex/beacon/enroll"]; p == 0 {
		t.Fatal("beacon enroll route not registered")
	}
	req := httptest.NewRequest("POST", "/api/neuroartex/beacon/enroll", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer some-beacon-key")
	h := s.requireAuth(s.requirePerm(mux))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !bytes.Contains(rec.Body.Bytes(), []byte("beacon key")) {
		t.Fatalf("beacon enroll did not reach handler: %d %s", rec.Code, rec.Body.String())
	}
	req = httptest.NewRequest("POST", "/api/neuroartex/c2/native/execute", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("c2 execute without session = %d, want 401", rec.Code)
	}
}

func TestNativeGenerateUsesPythonAdapterAndFlattensResult(t *testing.T) {
	s, _ := setupNativeC2Test(t)
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	s.m = &Manager{dir: root}
	// Refresh the test config with the native adapter pointing at this state dir.
	cfgPath := s.c2ConfigPath()
	if err := os.WriteFile(cfgPath, []byte(`{"default":"native","adapters":{"native":{"kind":"native","enabled":true,"state_dir":`+string(mustJSON(s.nativeC2Dir()))+`,"audit_log":`+string(mustJSON(filepath.Join(filepath.Dir(s.nativeC2Dir()), "audit.jsonl")))+`}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	pon := httptest.NewRequest("POST", "/api/neuroartex/c2/native/profiles", bytes.NewBufferString(`{"name":"default","protocol":"http","host":"127.0.0.1","port":8787,"sleep":5,"jitter":10}`))
	pon.SetPathValue("name", "native")
	prec := httptest.NewRecorder()
	s.nxSaveNativeProfile(prec, pon)
	if prec.Code != 200 {
		t.Fatalf("save profile: %d %s", prec.Code, prec.Body.String())
	}
	var generic map[string]any
	if err := json.Unmarshal(prec.Body.Bytes(), &generic); err != nil {
		t.Fatal(err)
	}
	profile, _ := generic["profile"].(map[string]any)
	profileID, _ := profile["id"].(string)
	if profileID == "" {
		t.Fatalf("missing profile id: %s", prec.Body.String())
	}

	body := `{"profile_id":"` + profileID + `","protocol":"http","host":"127.0.0.1","port":8787,"os":"linux","arch":"amd64"}`
	req := httptest.NewRequest("POST", "/api/neuroartex/c2/native/generate", bytes.NewBufferString(body))
	req.SetPathValue("name", "native")
	rec := httptest.NewRecorder()
	s.nxC2Generate(rec, req)
	if rec.Code != 200 {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		OK       bool   `json:"ok"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Filename != "artex_beacon.py" || out.Content == "" {
		t.Fatalf("bad generated output: %+v", out)
	}
	if out.Error != "" {
		t.Fatal(out.Error)
	}
}

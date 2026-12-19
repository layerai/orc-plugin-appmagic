// Package e2e runs the plugin inside orc against a fake of AppMagic's API:
// orc init, then orc feed update, then reads the snapshots orc pinned.
package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// login is the e2e account's base64(login:password), as the user sets it.
var login = base64.StdEncoding.EncodeToString([]byte("e2e@example.com:hunter2"))

// fakeAppMagic serves the endpoints the tests read. Like AppMagic, it takes
// the login as a Basic Authorization header.
type fakeAppMagic struct {
	mu       sync.Mutex
	server   *httptest.Server
	requests []*http.Request
	failWith int
}

func newFake(t *testing.T) *fakeAppMagic {
	f := &fakeAppMagic{}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/adint/application-ads", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []any{
			map[string]any{
				"id": "c80cd228-d2ce-44f7-a764-84411d935283", "store": 2, "storeApplicationId": "1482155847",
				"type": []any{"video"}, "videoUrl": "https://x.example/c1.mp4", "scorePrc": 98, "createdDate": "2026-12-01",
			},
			map[string]any{
				"id": "0b5a9e1c-4f7d-4a51-9e0f-6d1c2b3a4f5e", "store": 2, "storeApplicationId": "1482155847",
				"type": []any{"playable"}, "htmlUrl": "https://x.example/p1.html", "scorePrc": 71, "createdDate": "2026-11-20",
			},
		})
	})
	mux.HandleFunc("GET /v1/tops/applications", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, []any{
			map[string]any{"place": 1, "store": 2, "store_application_id": "1482155847", "value": 4100000},
			map[string]any{"place": 2, "store": 2, "store_application_id": "553834731", "value": 3900000},
		})
	})

	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r)
		fail := f.failWith
		f.mu.Unlock()

		switch {
		case r.Header.Get("Authorization") != "Basic "+login:
			writeJSON(w, 401, map[string]any{"code": 401, "message": "Unauthorized"})
		case fail != 0:
			writeJSON(w, fail, map[string]any{"code": 602, "message": "country: value is not allowed"})
		default:
			mux.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeAppMagic) fail(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failWith = status
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ---- Project ----

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..")
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()

	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// orc runs orc, pinned in go.mod as a tool, and returns its output and error.
func orc(t *testing.T, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command("go", append([]string{"tool", "orc"}, args...)...)
	cmd.Dir = repoRoot()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()

	return out.String(), err
}

func mustOrc(t *testing.T, args ...string) string {
	t.Helper()

	out, err := orc(t, args...)
	if err != nil {
		t.Fatalf("orc %s: %v\n%s", strings.Join(args, " "), err, out)
	}

	return out
}

func project(t *testing.T, f *fakeAppMagic) string {
	t.Helper()

	t.Setenv("ORC_CACHE_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ORC_CREDENTIAL_APPMAGIC", login)

	root := t.TempDir()
	cmd := exec.Command("go", "build", "-tags", "orctest", "-buildmode=c-shared", "-o", filepath.Join(root, "appmagic.wasm"), ".")
	cmd.Dir = repoRoot()
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the plugin: %v\n%s", err, out)
	}

	write(t, root, "project.yaml", `version: orc/v1
kind: Project
name: appmagic-e2e
plugins:
  appmagic: { path: appmagic.wasm, config: { base_url: "`+f.server.URL+`" } }
routes:
  feeds:
    "appmagic://": appmagic
locales: [en]
`)
	write(t, root, "feeds.yaml", `version: orc/v1
kind: Feed
name: top_creatives
source: appmagic://adint/application-ads?appIds=1482155847&country=US&dateFrom=4w&dateTo=yesterday&sort=score&aggregation=week&count=10
use: inspiration
on_change: pin
---
version: orc/v1
kind: Feed
name: chart
source: appmagic://tops/applications?store=2&country=US&sort=top_grossing&date=yesterday&limit=25
use: facts
on_change: pin
`)

	return root
}

type lockFile struct {
	Feeds map[string]struct {
		Data json.RawMessage `json:"data"`
	} `json:"feeds"`
	Plugins map[string]struct {
		Permissions struct {
			Credentials []map[string]string `json:"credentials"`
		} `json:"permissions"`
	} `json:"plugins"`
}

func readLock(t *testing.T, root string) lockFile {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, "orc.lock"))
	if err != nil {
		t.Fatal(err)
	}
	var l lockFile
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatalf("orc.lock: %v\n%s", err, data)
	}

	return l
}

// ---- Tests ----

func TestFeedsFromAppMagic(t *testing.T) {
	f := newFake(t)
	root := project(t, f)

	out := mustOrc(t, "init", "--yes", root)
	if !strings.Contains(out, "use credential appmagic") || !strings.Contains(out, "Authorization header") {
		t.Errorf("init does not say how the login is sent:\n%s", out)
	}

	mustOrc(t, "feed", "update", "-C", root)

	l := readLock(t, root)
	if creds := l.Plugins["appmagic"].Permissions.Credentials; len(creds) != 1 || creds[0]["prefix"] != "Basic " {
		t.Errorf("approved credentials = %v", creds)
	}

	var creatives []map[string]any
	if err := json.Unmarshal(l.Feeds["top_creatives"].Data, &creatives); err != nil {
		t.Fatalf("top_creatives snapshot: %v\n%s", err, l.Feeds["top_creatives"].Data)
	}
	if len(creatives) != 2 || creatives[0]["id"] != "c80cd228-d2ce-44f7-a764-84411d935283" || creatives[0]["rank"] != 1.0 || creatives[1]["htmlUrl"] != "https://x.example/p1.html" {
		t.Errorf("top_creatives = %v", creatives)
	}

	var chart []map[string]any
	if err := json.Unmarshal(l.Feeds["chart"].Data, &chart); err != nil || len(chart) != 2 || chart[0]["id"] != "1482155847" || chart[1]["rank"] != 2.0 || chart[1]["value"] != 3900000.0 {
		t.Errorf("chart = %s, %v", l.Feeds["chart"].Data, err)
	}

	// The requests asked for JSON, with relative dates resolved, and the
	// lock never holds the login.
	today := time.Now().UTC()
	from, to := today.AddDate(0, 0, -28).Format(time.DateOnly), today.AddDate(0, 0, -1).Format(time.DateOnly)
	f.mu.Lock()
	for _, r := range f.requests {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("%s asked for %q", r.URL.Path, r.Header.Get("Accept"))
		}
		if q := r.URL.Query(); r.URL.Path == "/v1/adint/application-ads" && (q.Get("dateFrom") != from || q.Get("dateTo") != to) {
			t.Errorf("dates = %s to %s, want %s to %s", q.Get("dateFrom"), q.Get("dateTo"), from, to)
		}
	}
	f.mu.Unlock()
	lock, _ := os.ReadFile(filepath.Join(root, "orc.lock"))
	if bytes.Contains(lock, []byte(login)) {
		t.Error("orc.lock holds the login")
	}
}

func TestAppMagicErrors(t *testing.T) {
	f := newFake(t)
	root := project(t, f)
	mustOrc(t, "init", "--yes", root)
	mustOrc(t, "feed", "update", "-C", root)
	before := readLock(t, root).Feeds["top_creatives"].Data

	// A feed that cannot be read keeps its snapshot, and orc says why.
	f.fail(422)
	out, _ := orc(t, "feed", "update", "-C", root, "top_creatives")
	if !strings.Contains(out, "country: value is not allowed") {
		t.Errorf("feed update against a 422:\n%s", out)
	}
	if after := readLock(t, root).Feeds["top_creatives"].Data; !bytes.Equal(before, after) {
		t.Error("a failed update replaced the snapshot")
	}

	// A wrong login is reported without the login in it.
	f.fail(0)
	wrong := base64.StdEncoding.EncodeToString([]byte("e2e@example.com:wrong"))
	t.Setenv("ORC_CREDENTIAL_APPMAGIC", wrong)
	out, _ = orc(t, "feed", "update", "-C", root, "chart")
	if !strings.Contains(out, "ORC_CREDENTIAL_APPMAGIC") || strings.Contains(out, wrong) {
		t.Errorf("feed update with a wrong login:\n%s", out)
	}
}

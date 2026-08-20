package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

type lockfileDoc struct {
	Format   int `json:"format"`
	Packages []struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"packages"`
}

type resultItem struct {
	PackageName   string `json:"package_name"`
	LockedVersion string `json:"locked_version"`
}

func setKeys(results []resultItem) map[string]bool {
	m := map[string]bool{}
	for _, r := range results {
		m[r.PackageName+"@"+r.LockedVersion] = true
	}
	return m
}

// TestVersionedManifestCrossLayerDrift reproduces the versioned-submit data
// drift end to end via the HTTP API. A manifest carrying datastore 1.0.0
// (dependency cache >=1.0.0) and cache 2.0.0 triggers the "v2" expansion path,
// which appends a synthetic canonical package before hashing but persists a
// two-package manifest. The result endpoint must report the two resolved
// packages, and the exported lockfile must round-trip to exactly that same
// result set; importing the exported lockfile must then validate against the
// stored results.
func TestVersionedManifestCrossLayerDrift(t *testing.T) {
	h := newTestServer(t)
	manifest := `{"packages":[{"name":"datastore","version":"1.0.0","dependencies":[{"name":"cache","constraint":">=1.0.0"}]},{"name":"cache","version":"2.0.0"}]}`

	id1, code := submitAndWait(t, h, manifest)
	if code != http.StatusCreated {
		t.Fatalf("first submit code=%d", code)
	}
	id2, code := submitAndWait(t, h, manifest)
	if code != http.StatusCreated {
		t.Fatalf("second submit code=%d", code)
	}
	if id1 != id2 {
		t.Fatalf("re-submit returned different id: %s != %s", id1, id2)
	}

	w := do(t, h, http.MethodGet, "/api/v1/parses/"+id1+"/result", "")
	if w.Code != http.StatusOK {
		t.Fatalf("result code=%d body=%s", w.Code, w.Body.String())
	}
	var results []resultItem
	if err := json.Unmarshal(w.Body.Bytes(), &results); err != nil {
		t.Fatalf("decode results: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("expected exactly 2 results, got %d: %v", len(results), results)
	}
	got := setKeys(results)
	if !got["datastore@1.0.0"] || !got["cache@2.0.0"] {
		t.Fatalf("unexpected result set: %v", results)
	}
	if got["canonical@1.0.0"] {
		t.Fatalf("result set must not contain synthetic canonical package: %v", results)
	}

	w = do(t, h, http.MethodGet, "/api/v1/parses/"+id1+"/lockfile", "")
	if w.Code != http.StatusOK {
		t.Fatalf("export code=%d body=%s", w.Code, w.Body.String())
	}
	exported := w.Body.String()

	var lf lockfileDoc
	if err := json.Unmarshal([]byte(exported), &lf); err != nil {
		t.Fatalf("decode exported lockfile: %v\n%s", err, exported)
	}
	if len(lf.Packages) != len(results) {
		t.Fatalf("exported lockfile has %d packages but result has %d; lockfile=%s", len(lf.Packages), len(results), exported)
	}
	lfSet := map[string]bool{}
	for _, p := range lf.Packages {
		if p.Name == "canonical" {
			t.Fatalf("exported lockfile must not contain synthetic canonical entry: %s", exported)
		}
		lfSet[p.Name+"@"+p.Version] = true
	}
	for k := range got {
		if !lfSet[k] {
			t.Fatalf("exported lockfile missing result %q: %s", k, exported)
		}
	}
	for k := range lfSet {
		if !got[k] {
			t.Fatalf("exported lockfile has extra entry %q not in results: %s", k, exported)
		}
	}

	w = do(t, h, http.MethodPost, "/api/v1/parses/"+id1+"/lockfile", exported)
	if w.Code != http.StatusOK {
		t.Fatalf("import code=%d body=%s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"valid":true`) {
		t.Fatalf("expected valid=true after importing own export: %s", w.Body.String())
	}
}


package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type updateTransport func(*http.Request) (*http.Response, error)

func (f updateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdateVersionAndAsset(t *testing.T) {
	for _, v := range []struct {
		candidate, installed string
		newer                bool
	}{
		{"v0.10.0", "v0.9.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.2", "v1.2.3", false},
		{"v1.2.4-beta", "v1.2.3", false},
		{"v1.2.4", "dev", false},
	} {
		if got := newerVersion(v.candidate, v.installed); got != v.newer {
			t.Errorf("%s vs %s: %v", v.candidate, v.installed, got)
		}
	}
	release := githubRelease{Tag: "v1.2.4", Assets: []releaseAsset{{
		Name: updateAssetName, State: "uploaded",
		URL:    "https://github.com/example/calculator/releases/download/v1.2.4/" + updateAssetName,
		Digest: "sha256:" + strings.Repeat("0", 64), Size: 100,
	}}}
	if _, ok, err := selectUpdate(release, "v1.2.3", "example/calculator"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	for _, unrelated := range []string{"https://example.com/update.exe", "http://github.com/example/calculator/releases/download/v1.2.4/" + updateAssetName} {
		release.Assets[0].URL = unrelated
		if _, ok, err := selectUpdate(release, "v1.2.3", "example/calculator"); ok || err == nil {
			t.Fatal("accepted unrelated download")
		}
	}
	release.Draft = true
	if _, ok, err := selectUpdate(release, "v1.2.3", "example/calculator"); ok || err != nil {
		t.Fatal("draft selected", err)
	}
}

func TestUpdateDownloadAndCleanup(t *testing.T) {
	// If a release executable is supplied, use that real Windows binary to
	// exercise the entire download and validation path without network access.
	payload := []byte("not an executable")
	realBuild := os.Getenv("ECO_UPDATE_TEST_EXE")
	if realBuild != "" {
		var err error
		payload, err = os.ReadFile(realBuild)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, corrupted := range []bool{false, true} {
		dir := t.TempDir()
		expected := fmt.Sprintf("sha256:%x", sha256.Sum256(payload))
		if corrupted {
			expected = "sha256:" + strings.Repeat("0", 64)
		}
		release := githubRelease{Tag: "v1.2.4", Body: "- Добавлено обновление.", Assets: []releaseAsset{{
			Name: updateAssetName, State: "uploaded",
			URL:    "https://github.com/example/calculator/releases/download/v1.2.4/" + updateAssetName,
			Digest: expected, Size: int64(len(payload)),
		}}}
		client := &http.Client{Transport: updateTransport(func(r *http.Request) (*http.Response, error) {
			var data []byte
			switch r.URL.String() {
			case "https://api.github.com/repos/example/calculator/releases/latest":
				data, _ = json.Marshal(release)
			case release.Assets[0].URL:
				data = payload
			default:
				t.Fatalf("unexpected request %s", r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data)), Header: make(http.Header)}, nil
		})}
		stage, err := checkForUpdate(context.Background(), client, filepath.Join(dir, "calculator.exe"), "v1.2.3", "example/calculator")
		if corrupted || realBuild == "" {
			if err == nil || stage != nil {
				t.Fatal("invalid update accepted")
			}
		} else {
			if err != nil || stage == nil || stage.Version != release.Tag || stage.Notes != release.Body {
				t.Fatal(stage, err)
			}
			stage.discard()
		}
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			t.Fatal("temporary download remained", entries, err)
		}
	}
}

func TestAutoUpdatePreference(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path, []byte(`{"Theme":"dark"}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	x := a.state().Config
	if !x.AutoUpdate || x.Theme != "dark" {
		t.Fatal("older settings did not receive the default")
	}
	x.AutoUpdate = false
	if _, err := a.change(x); err != nil {
		t.Fatal(err)
	}
	a, err = openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.state().Config.AutoUpdate {
		t.Fatal("manual opt-out was not saved")
	}
}

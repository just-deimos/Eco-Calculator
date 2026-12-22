package main

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Release builds set both values through the Go linker.
var appVersion = "dev"
var updateRepository = ""

const (
	updateAssetName       = "Eco-Calculator-windows-x64.exe"
	updateDirectoryPrefix = ".eco-update-"
	maxUpdateSize         = 100 << 20
	maxReleaseResponse    = 2 << 20
)

var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_.-]+$`)

func versionParts(s string) ([3]uint64, bool) {
	var parts [3]uint64
	m := versionPattern.FindStringSubmatch(s)
	if m == nil {
		return parts, false
	}
	for i := range parts {
		value, err := strconv.ParseUint(m[i+1], 10, 64)
		if err != nil {
			return parts, false
		}
		parts[i] = value
	}
	return parts, true
}

func newerVersion(candidate, current string) bool {
	a, ok := versionParts(candidate)
	b, valid := versionParts(current)
	if !ok || !valid {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

func updatesAvailable() bool {
	_, valid := versionParts(appVersion)
	return valid && repositoryPattern.MatchString(updateRepository)
}

func displayVersion() string {
	if appVersion == "dev" {
		return "Локальная сборка"
	}
	return strings.TrimPrefix(appVersion, "v")
}

type releaseAsset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

type githubRelease struct {
	Tag        string         `json:"tag_name"`
	Body       string         `json:"body"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

type updateInfo struct {
	Version string
	Notes   string
	Digest  string
	Size    int64
}

type stagedUpdate struct {
	updateInfo
	dir string
}

func (s *stagedUpdate) discard() {
	if s != nil {
		_ = os.RemoveAll(s.dir)
	}
}

func githubClient() *http.Client {
	return &http.Client{
		Timeout: 2 * time.Minute,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 || req.URL.Scheme != "https" {
				return errors.New("недопустимое перенаправление GitHub")
			}
			switch req.URL.Hostname() {
			case "api.github.com", "github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com", "github-releases.githubusercontent.com":
				return nil
			default:
				return errors.New("неизвестный сервер загрузки обновления")
			}
		},
	}
}

func fetchRelease(ctx context.Context, client *http.Client, endpoint string) (githubRelease, error) {
	var release githubRelease
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return release, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Eco-Calculator")
	resp, err := client.Do(req)
	if err != nil {
		return release, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return release, errors.New("публичный релиз пока недоступен")
	}
	if resp.StatusCode != http.StatusOK {
		return release, fmt.Errorf("GitHub вернул код %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseResponse+1))
	if err != nil {
		return release, err
	}
	if len(data) > maxReleaseResponse {
		return release, errors.New("слишком большой ответ GitHub")
	}
	err = json.Unmarshal(data, &release)
	return release, err
}

func selectUpdate(release githubRelease, current, repo string) (releaseAsset, bool, error) {
	if release.Draft || release.Prerelease || !newerVersion(release.Tag, current) {
		return releaseAsset{}, false, nil
	}
	expected := "https://github.com/" + repo + "/releases/download/" + release.Tag + "/" + updateAssetName
	for _, asset := range release.Assets {
		if asset.Name != updateAssetName || asset.State != "uploaded" {
			continue
		}
		if !strings.EqualFold(asset.URL, expected) || asset.Size <= 0 || asset.Size > maxUpdateSize || !validDigest(asset.Digest) {
			return releaseAsset{}, false, errors.New("релиз содержит некорректный файл обновления")
		}
		return asset, true, nil
	}
	return releaseAsset{}, false, errors.New("в релизе отсутствует сборка для Windows x64")
}

func validDigest(s string) bool {
	h, err := hex.DecodeString(strings.TrimPrefix(s, "sha256:"))
	return strings.HasPrefix(s, "sha256:") && err == nil && len(h) == sha256.Size
}

func downloadUpdate(ctx context.Context, client *http.Client, asset releaseAsset, release githubRelease, parentDir string) (*stagedUpdate, error) {
	dir, err := os.MkdirTemp(parentDir, updateDirectoryPrefix)
	if err != nil {
		return nil, err
	}
	stage := &stagedUpdate{updateInfo: updateInfo{Version: release.Tag, Notes: release.Body, Digest: asset.Digest, Size: asset.Size}, dir: dir}
	success := false
	defer func() {
		if !success {
			stage.discard()
		}
	}()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Eco-Calculator")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("загрузка обновления: HTTP %d", resp.StatusCode)
	}
	path := filepath.Join(dir, "application.exe")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, asset.Size+1))
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if n != asset.Size || !strings.EqualFold("sha256:"+hex.EncodeToString(hash.Sum(nil)), asset.Digest) {
		return nil, errors.New("контрольная сумма обновления не совпала")
	}
	if err := verifyExecutable(path); err != nil {
		return nil, err
	}
	meta, err := json.Marshal(stage.updateInfo)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "update.json"), meta, 0600); err != nil {
		return nil, err
	}
	success = true
	return stage, nil
}

func verifyExecutable(path string) error {
	f, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("некорректный EXE: %w", err)
	}
	machine := f.Machine
	f.Close()
	if machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		return errors.New("обновление предназначено для другой архитектуры")
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil || info.Path != "eco-calculator" {
		return errors.New("загруженный EXE не является Eco Calculator")
	}
	return nil
}

func checkForUpdate(ctx context.Context, client *http.Client, exe, current, repository string) (*stagedUpdate, error) {
	release, err := fetchRelease(ctx, client, "https://api.github.com/repos/"+repository+"/releases/latest")
	if err != nil {
		return nil, err
	}
	asset, found, err := selectUpdate(release, current, repository)
	if err != nil || !found {
		return nil, err
	}
	return downloadUpdate(ctx, client, asset, release, filepath.Dir(exe))
}

func releaseNotes(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "Описание изменений недоступно."
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "#")
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			line = "• " + line[2:]
		}
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// Reject absolute paths, drive names and directory traversal in installer arguments.
func safeFileName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name && !strings.ContainsAny(name, `\/:<>"|?*`)
}

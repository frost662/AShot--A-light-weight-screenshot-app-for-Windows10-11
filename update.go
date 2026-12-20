package main

// Update checks against the GitHub releases of this project. Portable so the
// version and release parsing can be tested off Windows. The Windows-only
// part (replacing the running exe) lives in update_win.go.

import (
	"bytes"
	"crypto/sha256"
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

const (
	releaseAPI  = "https://api.github.com/repos/frost662/ashot--a-light-weight-screenshot-app-for-windows10-11/releases/latest"
	maxAPIBytes = 1 << 20
	maxExeBytes = 200 << 20
)

// assetRE matches the release file the updater looks for, such as
// "AShot-Update v2.1.0.exe". GitHub turns the spaces into dots on upload, so
// "AShot-Update.v2.1.0.exe" is accepted too.
var assetRE = regexp.MustCompile(`^AShot-Update[ .]v(\d+\.\d+\.\d+)\.exe$`)

type updateInfo struct {
	Version string
	URL     string
	Size    int64
}

// parseVersion reads "2.1.0" or "v2.1.0".
func parseVersion(s string) ([3]int, bool) {
	var v [3]int
	parts := strings.Split(strings.TrimPrefix(s, "v"), ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v[i] = n
	}
	return v, true
}

// isNewer reports whether version a is greater than version b.
func isNewer(a, b [3]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// pickUpdate reads a GitHub release and returns the newest v<x.y.z>.exe asset
// that is newer than current. It reports false when there is nothing newer.
func pickUpdate(body []byte, current string) (updateInfo, bool, error) {
	var rel struct {
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return updateInfo{}, false, err
	}
	cur, ok := parseVersion(current)
	if !ok {
		return updateInfo{}, false, errors.New("this build has an invalid version")
	}
	var best updateInfo
	var bestV [3]int
	found := false
	for _, a := range rel.Assets {
		m := assetRE.FindStringSubmatch(a.Name)
		if m == nil || !strings.HasPrefix(a.URL, "https://github.com/") {
			continue
		}
		v, ok := parseVersion(m[1])
		if !ok || !isNewer(v, cur) {
			continue
		}
		if !found || isNewer(v, bestV) {
			best = updateInfo{Version: m[1], URL: a.URL, Size: a.Size}
			bestV, found = v, true
		}
	}
	return best, found, nil
}

// checkForUpdate asks GitHub for the latest release. It reports false when
// there is no newer version, or when no release has been published yet.
func checkForUpdate() (updateInfo, bool, error) {
	req, err := http.NewRequest("GET", releaseAPI, nil)
	if err != nil {
		return updateInfo{}, false, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "AShot/"+appVersion)
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return updateInfo{}, false, errors.New("no internet connection, or GitHub can't be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return updateInfo{}, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return updateInfo{}, false, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBytes))
	if err != nil {
		return updateInfo{}, false, err
	}
	return pickUpdate(body, appVersion)
}

// downloadUpdate saves the release exe in the temp folder and checks that it
// really is a Windows program of the expected size.
func downloadUpdate(u updateInfo) (string, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(u.URL)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	dst := filepath.Join(os.TempDir(), "AShot-v"+u.Version+".exe")
	f, err := os.Create(dst)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, maxExeBytes))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil && u.Size > 0 && n != u.Size {
		err = errors.New("the download was incomplete")
	}
	if err == nil {
		err = checkExe(dst)
	}
	if err != nil {
		os.Remove(dst)
		return "", err
	}
	return dst, nil
}

// checkExe confirms the file starts with the "MZ" header of a Windows program.
func checkExe(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var head [2]byte
	if _, err := io.ReadFull(f, head[:]); err != nil || string(head[:]) != "MZ" {
		return errors.New("the downloaded file is not a Windows program")
	}
	return nil
}

// moveFile moves src to dst, copying when they are on different drives.
func moveFile(src, dst string) error {
	if os.Rename(src, dst) == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		in.Close()
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	in.Close()
	if err != nil {
		os.Remove(dst)
		return err
	}
	return os.Remove(src)
}

// isUpdaterName reports whether a file name is an update file, such as
// "AShot-Update v2.1.0.exe". Started under that name, the file updates the
// installed AShot instead of opening it.
func isUpdaterName(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), "ashot-update")
}

// copyFile copies src to dst, replacing dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

// sameFile reports whether two files have identical contents.
func sameFile(a, b string) bool {
	ha, err1 := hashFile(a)
	hb, err2 := hashFile(b)
	return err1 == nil && err2 == nil && bytes.Equal(ha, hb)
}

func hashFile(p string) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

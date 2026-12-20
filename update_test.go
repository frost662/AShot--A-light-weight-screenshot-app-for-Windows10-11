package main

import "testing"

func TestParseVersion(t *testing.T) {
	cases := map[string]bool{"2.0.0": true, "v2.10.3": true, "2.0": false, "2.x.0": false, "-1.0.0": false}
	for s, ok := range cases {
		if _, got := parseVersion(s); got != ok {
			t.Errorf("parseVersion(%q) ok=%v, want %v", s, got, ok)
		}
	}
	a, _ := parseVersion("2.10.0")
	b, _ := parseVersion("2.9.9")
	if !isNewer(a, b) || isNewer(b, a) || isNewer(a, a) {
		t.Errorf("2.10.0 should be newer than 2.9.9 only")
	}
}

const releaseJSON = `{"tag_name":"v2.1.0","assets":[
 {"name":"AShot-Setup-2.1.0.exe","browser_download_url":"https://github.com/x/y/releases/download/v2.1.0/AShot-Setup-2.1.0.exe","size":1},
 {"name":"AShot-Update.v2.1.0.exe","browser_download_url":"https://github.com/x/y/releases/download/v2.1.0/v2.1.0.exe","size":4096},
 {"name":"AShot-Update v2.2.0.exe","browser_download_url":"http://evil.example/v2.2.0.exe","size":4096},
 {"name":"AShot-Update v2.0.5.exe","browser_download_url":"https://github.com/x/y/releases/download/v2.0.5/v2.0.5.exe","size":4096}
]}`

func TestPickUpdate(t *testing.T) {
	// v2.2.0 is skipped because it is not served from GitHub over https.
	u, ok, err := pickUpdate([]byte(releaseJSON), "2.0.0")
	if err != nil || !ok {
		t.Fatalf("expected an update, got ok=%v err=%v", ok, err)
	}
	if u.Version != "2.1.0" || u.Size != 4096 {
		t.Errorf("picked %+v", u)
	}
	if _, ok, _ := pickUpdate([]byte(releaseJSON), "2.1.0"); ok {
		t.Errorf("same version should not offer an update")
	}
	if _, ok, _ := pickUpdate([]byte(releaseJSON), "3.0.0"); ok {
		t.Errorf("newer local version should not offer an update")
	}
	if _, _, err := pickUpdate([]byte("not json"), "2.0.0"); err == nil {
		t.Errorf("bad JSON should be an error")
	}
}

func TestUpdaterName(t *testing.T) {
	yes := []string{"AShot-Update v2.1.0.exe", "AShot-Update.v2.1.0.exe", "ashot-update v2.1.0.EXE"}
	no := []string{"AShot.exe", "AShot-v2.1.0.exe", "AShot-Setup-2.1.0.exe"}
	for _, n := range yes {
		if !isUpdaterName(n) {
			t.Errorf("%q should be an update file", n)
		}
	}
	for _, n := range no {
		if isUpdaterName(n) {
			t.Errorf("%q should not be an update file", n)
		}
	}
}

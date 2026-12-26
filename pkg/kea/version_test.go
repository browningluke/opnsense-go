package kea

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
)

// shortcut: copied from pkg/interfaces/assignment_test.go; move both to a shared test helper if a third package needs it.

// opnsenseVersion returns the target's product_version, e.g. "26.7.11p3".
func opnsenseVersion(t *testing.T) string {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, os.Getenv("OPNSENSE_URI")+"/api/core/firmware/status", nil)
	if err != nil {
		t.Fatalf("firmware status: %v", err)
	}
	req.SetBasicAuth(os.Getenv("OPNSENSE_API_KEY"), os.Getenv("OPNSENSE_API_SECRET"))
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("firmware status: %v", err)
	}
	defer resp.Body.Close()
	var status struct {
		Product struct {
			Version string `json:"product_version"`
		} `json:"product"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil || status.Product.Version == "" {
		t.Fatalf("firmware status: no product_version (http %d, %v)", resp.StatusCode, err)
	}
	return status.Product.Version
}

// versionBelow reports whether an OPNsense version like "26.7.6" or "26.7.11p1" is older than want.
func versionBelow(v string, want ...int) bool {
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	for i, w := range want {
		n := 0
		if i < len(parts) {
			digits := parts[i]
			if j := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); j >= 0 {
				digits = digits[:j]
			}
			n, _ = strconv.Atoi(digits)
		}
		if n != w {
			return n < w
		}
	}
	return false
}

func TestKeaVersionBelow(t *testing.T) {
	for v, below := range map[string]bool{"26.7": true, "26.7.4": true, "26.7.5": false, "26.7.11p3": false, "26.1.11": true, "27.1": false} {
		if got := versionBelow(v, 26, 7, 5); got != below {
			t.Errorf("versionBelow(%q, 26.7.5) = %v, want %v", v, got, below)
		}
	}
}

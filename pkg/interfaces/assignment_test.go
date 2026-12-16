package interfaces

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// Requires OPNsense >= 26.7.7 (core interfaces/assignment API).
func TestAssignment(t *testing.T) {
	// 26.7 to 26.7.6 serve the API but addItem returns a random UUID instead of
	// the optN identifier that getItem/delItem expect (opnsense/core 26.7.7).
	if v := opnsenseVersion(t); versionBelow(v, 26, 7, 7) {
		t.Skipf("interfaces/assignment API needs OPNsense 26.7.7+, target runs %s", v)
	}
	c := Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
	ctx := context.Background()

	// The CI VM only has a single NIC, so assign a VLAN device on top of it.
	vlanID, err := c.AddVlan(ctx, &Vlan{Description: "assign test", Parent: "vtnet0", Tag: "3901", Priority: "0"})
	if err != nil {
		t.Fatalf("AddVlan: %v", err)
	}
	vlan, err := c.GetVlan(ctx, vlanID)
	if err != nil {
		t.Fatalf("GetVlan: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteVlan(ctx, vlanID); err != nil {
			t.Errorf("DeleteVlan: %v", err)
		}
	})

	a := &Assignment{
		Description: "TFTEST",
		Device:      api.SelectedMap(vlan.Device),
		Enable:      "1",
		Lock:        "0",
		IPv4Type:    "staticv4",
		IPv4Address: "192.0.2.1/24",
	}
	ifname, err := c.AddAssignment(ctx, a)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("interfaces/assignment API needs OPNsense 26.7.7+")
		}
		t.Fatalf("AddAssignment: %v", err)
	}
	t.Logf("assigned %s as %s", vlan.Device, ifname)
	t.Cleanup(func() {
		if err := c.DeleteAssignment(ctx, ifname); err != nil {
			t.Errorf("DeleteAssignment: %v", err)
		}
	})

	got, err := c.GetAssignment(ctx, ifname)
	if err != nil {
		t.Fatalf("GetAssignment: %v", err)
	}
	if got.Description != a.Description || string(got.Device) != vlan.Device || got.IPv4Address != a.IPv4Address {
		t.Fatalf("GetAssignment mismatch: %+v", got)
	}

	a.Description = "TFTEST2"
	a.IPv4Address = "192.0.2.2/24"
	if err := c.UpdateAssignment(ctx, ifname, a); err != nil {
		t.Fatalf("UpdateAssignment: %v", err)
	}
	got, err = c.GetAssignment(ctx, ifname)
	if err != nil {
		t.Fatalf("GetAssignment after update: %v", err)
	}
	if got.Description != "TFTEST2" || got.IPv4Address != "192.0.2.2/24" {
		t.Fatalf("update not applied: %+v", got)
	}
}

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

// versionBelow reports whether an OPNsense version like "26.7.6" or "26.7_4" is older than want.
func versionBelow(v string, want ...int) bool {
	parts := strings.FieldsFunc(v, func(r rune) bool { return r == '.' || r == '_' || r == '-' })
	for i, w := range want {
		n := 0
		if i < len(parts) {
			// Hotfix releases append a suffix to the last part ("26.7.11p1"): parse the leading digits.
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

func TestVersionBelow(t *testing.T) {
	for v, below := range map[string]bool{"26.7": true, "26.7.6": true, "26.7.7": false, "26.7.9": false, "26.1.11": true, "27.1": false, "26.7.7_1": false, "26.7.11p1": false, "26.7.6p2": true} {
		if got := versionBelow(v, 26, 7, 7); got != below {
			t.Errorf("versionBelow(%q, 26.7.7) = %v, want %v", v, got, below)
		}
	}
}

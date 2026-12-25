package firewallmap

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func testController(t *testing.T) *Controller {
	t.Helper()
	if os.Getenv("OPNSENSE_URI") == "" {
		t.Skip("OPNSENSE_URI not set")
	}
	return &Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
}

// TestSettings changes every general setting, reads them back and restores
// the original settings. It does not reconfigure, so the collector and the
// blocklist aliases are left alone. os-firewall-map is a third-party plugin
// (DashboardPlus repository), so CI skips this test.
func TestSettings(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.SettingsGet(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-firewall-map plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.SettingsSet(ctx, &orig.Firewallmap); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.Firewallmap
	g := &want.General
	g.Provider = "dbip"
	g.DiscoverExternalIp = "1"
	g.Latitude = "45.4642"
	g.Longitude = "9.19"
	g.Ipv6Home = "ipv4"
	g.Crowdsec = "0"
	g.ThreatLists = api.SelectedMapList{"FWMAP_Feodo", "FWMAP_Spamhaus_DROP"}
	g.OperationalSets = api.SelectedMapList{"bogons"}
	g.CarpBackupView = "own"
	g.RecordThreats = "0"
	g.BlocklistAliases = "1"
	g.AuditLog = "1"
	g.UpdateDays = "7"
	g.IntervalMin = "5"
	g.IntervalMax = "120"
	g.HelperMemory = "128"
	g.MaxFlows = "300"
	if res, err := c.SettingsSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.SettingsGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Firewallmap, want) {
		t.Fatalf("read back %+v, want %+v", got.Firewallmap, want)
	}
}

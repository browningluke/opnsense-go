package core

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// testPlugin is a small theme with no service, safe to install and remove.
const testPlugin = "os-theme-cicada"

func TestFirmwarePackage(t *testing.T) {
	if os.Getenv("OPNSENSE_URI") == "" {
		t.Skip("OPNSENSE_URI not set")
	}
	c := &Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
	ctx := context.Background()

	running, err := c.FirmwareRunning(ctx)
	if err != nil || (running.Status != "ready" && running.Status != "busy") {
		t.Fatalf("FirmwareRunning = %+v, %v", running, err)
	}
	if _, err := c.FirmwareUpgradeStatus(ctx); err != nil {
		t.Fatalf("FirmwareUpgradeStatus: %v", err)
	}
	// Info lists remote packages (pkg rquery against the mirror), and installing needs the
	// mirror plus an up-to-date core. CI's runners reach the mirror only some of the time.
	if os.Getenv("OPNSENSE_TEST_FIRMWARE_PLUGIN") != "1" {
		t.Skip("OPNSENSE_TEST_FIRMWARE_PLUGIN=1 required for the info check and the install/remove round trip")
	}
	info, err := c.FirmwareInfo(ctx)
	if err != nil {
		t.Fatalf("FirmwareInfo: %v", err)
	}
	if info.ProductVersion == "" || len(info.Plugin) == 0 {
		t.Fatalf("FirmwareInfo = version %q, %d plugins", info.ProductVersion, len(info.Plugin))
	}
	if pluginInstalled(t, c, testPlugin) {
		t.Fatalf("%s is already installed; remove it first", testPlugin)
	}

	runJob(t, c, func() (*FirmwareActionResult, error) { return c.FirmwareInstall(ctx, testPlugin) })
	if !pluginInstalled(t, c, testPlugin) {
		t.Fatalf("%s not installed after the install job", testPlugin)
	}
	runJob(t, c, func() (*FirmwareActionResult, error) { return c.FirmwareRemove(ctx, testPlugin) })
	if pluginInstalled(t, c, testPlugin) {
		t.Fatalf("%s still installed after the remove job", testPlugin)
	}
}

// runJob starts a firmware job and waits until its log replaces the previous one and reads done.
func runJob(t *testing.T, c *Controller, start func() (*FirmwareActionResult, error)) {
	t.Helper()
	ctx := context.Background()
	before, err := c.FirmwareUpgradeStatus(ctx)
	if err != nil {
		t.Fatalf("FirmwareUpgradeStatus: %v", err)
	}
	res, err := start()
	if err != nil || res.Status != "ok" {
		t.Fatalf("start job = %+v, %v", res, err)
	}
	for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		st, err := c.FirmwareUpgradeStatus(ctx)
		if err != nil {
			t.Fatalf("FirmwareUpgradeStatus: %v", err)
		}
		if st.Status == "done" && st.Log != before.Log {
			return
		}
	}
	t.Fatal("firmware job did not finish within 10 minutes")
}

func pluginInstalled(t *testing.T, c *Controller, name string) bool {
	t.Helper()
	info, err := c.FirmwareInfo(context.Background())
	if err != nil {
		t.Fatalf("FirmwareInfo: %v", err)
	}
	for _, p := range info.Plugin {
		if p.Name == name {
			return p.Installed == "1"
		}
	}
	return false
}

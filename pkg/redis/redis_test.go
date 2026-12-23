package redis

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

// TestSettings sets a field in every section, reads them back and restores
// the original settings. It does not reconfigure, so a running Redis is left
// alone.
func TestSettings(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.SettingsGet(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-redis plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.SettingsSet(ctx, &orig.Redis); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.Redis
	want.General.Listen = api.SelectedMapList{"wan"}
	want.General.Port = "6380"
	want.General.LogLevel = "notice"
	want.General.SyslogFacility = "LOCAL3"
	want.General.Databases = "8"
	want.Security.Password = "tf-test-redis-password"
	want.Security.DisableCommands = api.SelectedMapList{"DEBUG", "FLUSHALL"}
	want.Limits.MaxMemory = "64"
	want.Limits.MaxMemoryPolicy = "allkeys-lru"
	want.Slowlog.SlowerThan = "20000"
	want.Slowlog.MaxLen = "256"
	if res, err := c.SettingsSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.SettingsGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Redis, want) {
		t.Fatalf("read back %+v, want %+v", got.Redis, want)
	}
}

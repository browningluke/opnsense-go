package diagnostics

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func TestSystemHealth(t *testing.T) {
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

	before, err := c.SystemHealthGet(ctx)
	if err != nil && strings.Contains(err.Error(), "status code 404") {
		t.Skip("diagnostics/systemhealth/get needs OPNsense 26.7 or later")
	}
	if err != nil {
		t.Fatalf("SystemHealthGet: %v", err)
	}
	t.Cleanup(func() {
		if res, err := c.SystemHealthSet(ctx, &before.SystemHealth); err != nil || res.Result != "saved" {
			t.Errorf("SystemHealthSet (restore) = %+v, %v", res, err)
		}
	})

	want := SystemHealth{Enabled: "0"}
	if before.SystemHealth.Enabled == "0" {
		want.Enabled = "1"
	}
	if res, err := c.SystemHealthSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("SystemHealthSet = %+v, %v", res, err)
	}
	got, err := c.SystemHealthGet(ctx)
	if err != nil || got.SystemHealth != want {
		t.Fatalf("SystemHealthGet after set = %+v, %v", got, err)
	}
}

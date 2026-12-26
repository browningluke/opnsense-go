package bind

import (
	"context"
	"os"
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

func skipWithoutPlugin(t *testing.T, err error) {
	t.Helper()
	if err != nil && strings.Contains(err.Error(), "status code 404") {
		t.Skip("os-bind plugin not installed")
	}
}

// TestGeneral changes one setting, reads it back and restores the original.
func TestGeneral(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.GeneralGet(ctx)
	skipWithoutPlugin(t, err)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.GeneralSet(ctx, &orig.General); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.General
	want.LogSize = "6"
	if orig.General.LogSize == "6" {
		want.LogSize = "7"
	}
	want.RndcSecret = "" // omitted from the request, so OPNsense keeps its key
	if res, err := c.GeneralSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.GeneralGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.General.LogSize != want.LogSize {
		t.Fatalf("logsize = %q, want %q", got.General.LogSize, want.LogSize)
	}
	if got.General.RndcSecret != orig.General.RndcSecret {
		t.Fatal("rndcsecret changed by an update that left it empty")
	}
}

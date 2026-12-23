package hwprobe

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

// TestGeneral flips enabled, reads it back and restores the original setting.
func TestGeneral(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	orig, err := c.GeneralGet(ctx)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("os-hw-probe plugin not installed")
		}
		t.Fatal(err)
	}
	defer func() {
		if _, err := c.GeneralSet(ctx, &orig.General); err != nil {
			t.Errorf("restore: %v", err)
		}
	}()

	want := orig.General
	want.Enabled = "1"
	if orig.General.Enabled == "1" {
		want.Enabled = "0"
	}
	if res, err := c.GeneralSet(ctx, &want); err != nil || res.Result != "saved" {
		t.Fatalf("set: %+v, %v", res, err)
	}
	got, err := c.GeneralGet(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.General, want) {
		t.Fatalf("read back %+v, want %+v", got.General, want)
	}
}

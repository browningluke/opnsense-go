package firewall

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func TestSourceNatMode(t *testing.T) {
	controller := Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
	ctx := context.Background()

	respGet, err := controller.SourceNatGet(ctx)
	if err != nil {
		t.Fatalf("SourceNatGet failed: %v", err)
	}
	orig := respGet.Filter
	if orig.General.SnatMode == "" {
		t.Fatal("Expected general.snat_mode to be set")
	}

	t.Cleanup(func() {
		if _, err := controller.SourceNatUpdate(ctx, &orig); err != nil {
			t.Errorf("SourceNatUpdate (restore) failed: %v", err)
		}
		if res, err := controller.SourceNatApply(ctx); err != nil || res.Status == "" {
			t.Errorf("SourceNatApply failed: %v %+v", err, res)
		}
	})

	updated := orig
	// Pick a mode that differs from the current one, so the test proves a change.
	updated.General.SnatMode = api.SelectedMap("hybrid")
	if orig.General.SnatMode == "hybrid" {
		updated.General.SnatMode = api.SelectedMap("automatic")
	}
	if res, err := controller.SourceNatUpdate(ctx, &updated); err != nil || res.Result != "saved" {
		t.Fatalf("SourceNatUpdate failed: %v %+v", err, res)
	}
	respGet, err = controller.SourceNatGet(ctx)
	if err != nil {
		t.Fatalf("SourceNatGet (after update) failed: %v", err)
	}
	if respGet.Filter.General.SnatMode != updated.General.SnatMode {
		t.Fatalf("snat_mode not updated; got %q", respGet.Filter.General.SnatMode)
	}
}

package ids

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
	"github.com/browningluke/opnsense-go/pkg/errs"
)

func testController() *Controller {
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

// enableRuleset enables a ruleset for the test and restores its state afterwards.
// IDS itself stays disabled, so nothing is downloaded or started.
func enableRuleset(t *testing.T, c *Controller, filename string) {
	t.Helper()
	ctx := context.Background()
	before, err := c.GetRuleset(ctx, filename)
	if err != nil {
		t.Fatalf("GetRuleset: %v", err)
	}
	t.Cleanup(func() {
		if err := c.SetRuleset(ctx, filename, before.Enabled == "1"); err != nil {
			t.Errorf("SetRuleset (restore): %v", err)
		}
	})
	if err := c.SetRuleset(ctx, filename, true); err != nil {
		t.Fatalf("SetRuleset: %v", err)
	}
}

func TestRuleset(t *testing.T) {
	c := testController()
	ctx := context.Background()
	const filename = "abuse.ch.feodotracker.rules"

	enableRuleset(t, c, filename)
	got, err := c.GetRuleset(ctx, filename)
	if err != nil || got.Enabled != "1" || got.Filename != filename || got.Description == "" {
		t.Fatalf("GetRuleset after enable = %+v, %v", got, err)
	}

	names, err := c.PolicyRulesetNames(ctx)
	if err != nil {
		t.Fatalf("PolicyRulesetNames: %v", err)
	}
	found := false
	for _, name := range names {
		found = found || name == filename
	}
	if !found {
		t.Fatalf("PolicyRulesetNames = %v, want %s", names, filename)
	}

	if err := c.SetRuleset(ctx, filename, false); err != nil {
		t.Fatalf("SetRuleset(false): %v", err)
	}
	if got, err = c.GetRuleset(ctx, filename); err != nil || got.Enabled != "0" {
		t.Fatalf("GetRuleset after disable = %+v, %v", got, err)
	}

	if _, err := c.GetRuleset(ctx, "tfacc-missing.rules"); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("GetRuleset(missing) error = %v, want ErrNotFound", err)
	}
	if err := c.SetRuleset(ctx, "tfacc-missing.rules", true); err == nil {
		t.Fatal("SetRuleset(missing) succeeded")
	}
}

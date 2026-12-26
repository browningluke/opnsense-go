package ids

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
	"github.com/browningluke/opnsense-go/pkg/errs"
)

func TestPolicy(t *testing.T) {
	c := testController()
	ctx := context.Background()
	const filename = "abuse.ch.sslblacklist.rules"

	// A policy can only reference enabled rulesets, by the UUID of their file entry.
	enableRuleset(t, c, filename)
	names, err := c.PolicyRulesetNames(ctx)
	if err != nil {
		t.Fatalf("PolicyRulesetNames: %v", err)
	}
	rulesetID := ""
	for id, name := range names {
		if name == filename {
			rulesetID = id
		}
	}
	if rulesetID == "" {
		t.Fatalf("PolicyRulesetNames = %v, want %s", names, filename)
	}

	policy := &Policy{
		Enabled:     "1",
		Priority:    "5",
		Action:      api.SelectedMapList{"alert", "drop"},
		Rulesets:    api.SelectedMapList{rulesetID},
		Content:     api.SelectedMapList{},
		NewAction:   "drop",
		Description: "tfacc-policy",
	}
	id, err := c.AddPolicy(ctx, policy)
	if err != nil {
		t.Fatalf("AddPolicy: %v", err)
	}
	t.Cleanup(func() { _ = c.DeletePolicy(ctx, id) })

	got, err := c.GetPolicy(ctx, id)
	if err != nil {
		t.Fatalf("GetPolicy: %v", err)
	}
	if got.Priority != "5" || got.NewAction != "drop" || !slices.Equal(got.Action, policy.Action) ||
		!slices.Equal(got.Rulesets, policy.Rulesets) || len(got.Content) != 0 || got.Description != "tfacc-policy" {
		t.Fatalf("GetPolicy = %+v", got)
	}

	policy.Enabled = "0"
	policy.Action = api.SelectedMapList{}
	policy.Rulesets = api.SelectedMapList{}
	policy.NewAction = "default"
	if err := c.UpdatePolicy(ctx, id, policy); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	if got, err = c.GetPolicy(ctx, id); err != nil || got.Enabled != "0" || got.NewAction != "default" ||
		len(got.Action) != 0 || len(got.Rulesets) != 0 {
		t.Fatalf("GetPolicy after update = %+v, %v", got, err)
	}

	if err := c.DeletePolicy(ctx, id); err != nil {
		t.Fatalf("DeletePolicy: %v", err)
	}
	if _, err := c.GetPolicy(ctx, id); !errors.Is(err, errs.ErrNotFound) {
		t.Fatalf("GetPolicy after delete error = %v, want ErrNotFound", err)
	}
}

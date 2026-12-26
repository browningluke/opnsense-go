package bind

import (
	"context"
	"testing"
)

// TestPrimaryDomain checks the new fields round-trip and that a caller which
// leaves them unset (as callers built before they existed do) keeps them.
func TestPrimaryDomain(t *testing.T) {
	c := testController(t)
	ctx := context.Background()

	d := &PrimaryDomain{
		DomainName:        "tf-test-go.example",
		Enabled:           "0",
		AllowRndcTransfer: "1",
		AllowRndcUpdate:   "0",
		TimeToLive:        "86400",
		Refresh:           "21600",
		Retry:             "3600",
		Expire:            "3542400",
		Negative:          "3600",
		MailAdmin:         "hostmaster.example",
		DnsServer:         "ns1.example",
	}
	id, err := c.AddPrimaryDomain(ctx, d)
	skipWithoutPlugin(t, err)
	if id != "" {
		defer func() {
			if err := c.DeletePrimaryDomain(ctx, id); err != nil {
				t.Errorf("delete: %v", err)
			}
		}()
	}
	if err != nil {
		t.Fatal(err)
	}

	got, err := c.GetPrimaryDomain(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Type != "primary" || got.AllowRndcTransfer != "1" || got.AllowRndcUpdate != "0" {
		t.Fatalf("read back type=%q allowrndctransfer=%q allowrndcupdate=%q", got.Type, got.AllowRndcTransfer, got.AllowRndcUpdate)
	}

	old := *d
	old.AllowRndcTransfer, old.AllowRndcUpdate = "", ""
	old.Refresh = "7200"
	if err := c.UpdatePrimaryDomain(ctx, id, &old); err != nil {
		t.Fatal(err)
	}
	got, err = c.GetPrimaryDomain(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Refresh != "7200" || got.AllowRndcTransfer != "1" || got.AllowRndcUpdate != "0" {
		t.Fatalf("after update refresh=%q allowrndctransfer=%q allowrndcupdate=%q", got.Refresh, got.AllowRndcTransfer, got.AllowRndcUpdate)
	}
}

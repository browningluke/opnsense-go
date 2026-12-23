package core

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func TestFirmwareSettings(t *testing.T) {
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

	before, err := c.FirmwareGet(ctx)
	if err != nil {
		t.Fatalf("FirmwareGet: %v", err)
	}
	t.Cleanup(func() {
		if res, err := c.FirmwareSet(ctx, &before.Firmware); err != nil || res.Status != "ok" {
			t.Errorf("restore = %+v, %v", res, err)
		}
	})

	// Reboot only changes what happens after the next update, so it is safe to flip.
	want := before.Firmware
	want.Reboot = "1"
	res, err := c.FirmwareSet(ctx, &want)
	if err != nil || res.Status != "ok" {
		t.Fatalf("FirmwareSet = %+v, %v", res, err)
	}
	got, err := c.FirmwareGet(ctx)
	if err != nil {
		t.Fatalf("FirmwareGet: %v", err)
	}
	if got.Firmware.Reboot != "1" || got.Firmware.Mirror != before.Firmware.Mirror {
		t.Fatalf("FirmwareGet after set = %+v, want reboot 1 and mirror %q", got.Firmware, before.Firmware.Mirror)
	}

	// A rejected value comes back as status "failure" with the validation message.
	bad := before.Firmware
	bad.Subscription = "not a key!"
	res, err = c.FirmwareSet(ctx, &bad)
	if err != nil || res.Status != "failure" || res.StatusMsg == nil {
		t.Fatalf("FirmwareSet with an invalid subscription = %+v, %v", res, err)
	}
}

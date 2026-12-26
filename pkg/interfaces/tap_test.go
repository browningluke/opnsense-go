package interfaces

import (
	"context"
	"strings"
	"testing"
)

// OPNsense assigns deviceId and deviceName; neither may be posted as "".
func TestTap(t *testing.T) {
	c := tunnelsTestController()
	ctx := context.Background()

	tap := &Tap{Description: "test tap"}
	id, err := c.AddTap(ctx, tap)
	if err != nil {
		if strings.Contains(err.Error(), "status code 404") {
			t.Skip("interfaces/tap_settings requires OPNsense 26.7.9 or later")
		}
		t.Fatalf("AddTap: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteTap(ctx, id); err != nil {
			t.Errorf("DeleteTap: %v", err)
		}
	})

	got, err := c.GetTap(ctx, id)
	if err != nil || got.Description != "test tap" || got.DeviceId == "" || got.DeviceName != "tap0"+got.DeviceId {
		t.Fatalf("GetTap = %+v, %v", got, err)
	}

	tap.Description = "test tap updated"
	if err := c.UpdateTap(ctx, id, tap); err != nil {
		t.Fatalf("UpdateTap: %v", err)
	}
	got2, err := c.GetTap(ctx, id)
	if err != nil || got2.Description != "test tap updated" || got2.DeviceName != got.DeviceName {
		t.Fatalf("GetTap after update = %+v, %v", got2, err)
	}
}

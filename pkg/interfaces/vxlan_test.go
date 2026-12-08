package interfaces

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// OPNsense assigns deviceId; posting it as "" fails with "A value is required".
func TestVxlan(t *testing.T) {
	c := Controller{Api: api.NewClient(api.Options{
		Uri:           os.Getenv("OPNSENSE_URI"),
		APIKey:        os.Getenv("OPNSENSE_API_KEY"),
		APISecret:     os.Getenv("OPNSENSE_API_SECRET"),
		AllowInsecure: true,
		MaxBackoff:    30,
		MinBackoff:    1,
		MaxRetries:    4,
	})}
	ctx := context.Background()

	v := &Vxlan{VxlanId: "100", Local: "10.0.2.15", Remote: "192.0.2.1"}
	id, err := c.AddVxlan(ctx, v)
	if err != nil {
		t.Fatalf("AddVxlan: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteVxlan(ctx, id); err != nil {
			t.Errorf("DeleteVxlan: %v", err)
		}
	})

	got, err := c.GetVxlan(ctx, id)
	if err != nil || got.VxlanId != "100" || got.DeviceId == "" {
		t.Fatalf("GetVxlan = %+v, %v", got, err)
	}

	v.Remote = "192.0.2.2"
	if err := c.UpdateVxlan(ctx, id, v); err != nil {
		t.Fatalf("UpdateVxlan: %v", err)
	}
	got, err = c.GetVxlan(ctx, id)
	if err != nil || got.Remote != "192.0.2.2" || got.DeviceId == "" {
		t.Fatalf("GetVxlan after update = %+v, %v", got, err)
	}
}

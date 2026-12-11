package interfaces

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func tunnelsTestController() *Controller {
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

// OPNsense assigns deviceId; it must not be posted as "".
func TestLoopback(t *testing.T) {
	c := tunnelsTestController()
	ctx := context.Background()

	lo := &Loopback{Description: "test loopback"}
	id, err := c.AddLoopback(ctx, lo)
	if err != nil {
		t.Fatalf("AddLoopback: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteLoopback(ctx, id); err != nil {
			t.Errorf("DeleteLoopback: %v", err)
		}
	})

	got, err := c.GetLoopback(ctx, id)
	if err != nil || got.Description != "test loopback" || got.DeviceId == "" {
		t.Fatalf("GetLoopback = %+v, %v", got, err)
	}

	lo.Description = "test loopback updated"
	if err := c.UpdateLoopback(ctx, id, lo); err != nil {
		t.Fatalf("UpdateLoopback: %v", err)
	}
	got2, err := c.GetLoopback(ctx, id)
	if err != nil || got2.Description != "test loopback updated" || got2.DeviceId != got.DeviceId {
		t.Fatalf("GetLoopback after update = %+v, %v", got2, err)
	}
}

// OPNsense assigns gifif; noclamp is left unset because it only exists on 26.7+.
func TestGif(t *testing.T) {
	c := tunnelsTestController()
	ctx := context.Background()

	gif := &Gif{LocalAddress: "wan", RemoteAddress: "192.0.2.1", TunnelLocalAddress: "10.99.0.1",
		TunnelRemoteAddress: "10.99.0.2", TunnelRemoteNet: "30", Description: "test gif", Link1: "0", Link2: "0"}
	id, err := c.AddGif(ctx, gif)
	if err != nil {
		t.Fatalf("AddGif: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteGif(ctx, id); err != nil {
			t.Errorf("DeleteGif: %v", err)
		}
	})

	got, err := c.GetGif(ctx, id)
	if err != nil || got.RemoteAddress != "192.0.2.1" || got.Device == "" {
		t.Fatalf("GetGif = %+v, %v", got, err)
	}

	gif.RemoteAddress = "192.0.2.2"
	gif.Link1 = "1"
	if err := c.UpdateGif(ctx, id, gif); err != nil {
		t.Fatalf("UpdateGif: %v", err)
	}
	got, err = c.GetGif(ctx, id)
	if err != nil || got.RemoteAddress != "192.0.2.2" || got.Link1 != "1" || got.Device == "" {
		t.Fatalf("GetGif after update = %+v, %v", got, err)
	}
}

// OPNsense assigns greif.
func TestGre(t *testing.T) {
	c := tunnelsTestController()
	ctx := context.Background()

	gre := &Gre{LocalAddress: "wan", RemoteAddress: "192.0.2.1", TunnelLocalAddress: "10.98.0.1",
		TunnelRemoteAddress: "10.98.0.2", TunnelRemoteNet: "30", Description: "test gre"}
	id, err := c.AddGre(ctx, gre)
	if err != nil {
		t.Fatalf("AddGre: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteGre(ctx, id); err != nil {
			t.Errorf("DeleteGre: %v", err)
		}
	})

	got, err := c.GetGre(ctx, id)
	if err != nil || got.TunnelLocalAddress != "10.98.0.1" || got.Device == "" {
		t.Fatalf("GetGre = %+v, %v", got, err)
	}

	gre.TunnelRemoteNet = "31"
	if err := c.UpdateGre(ctx, id, gre); err != nil {
		t.Fatalf("UpdateGre: %v", err)
	}
	got, err = c.GetGre(ctx, id)
	if err != nil || got.TunnelRemoteNet != "31" || got.Device == "" {
		t.Fatalf("GetGre after update = %+v, %v", got, err)
	}
}

// origin is read-only ("manual" for API-created entries).
func TestNeighbor(t *testing.T) {
	c := tunnelsTestController()
	ctx := context.Background()

	nb := &Neighbor{MacAddress: "00:11:22:33:44:55", IpAddress: "10.0.2.200", Description: "test neighbor"}
	id, err := c.AddNeighbor(ctx, nb)
	if err != nil {
		t.Fatalf("AddNeighbor: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteNeighbor(ctx, id); err != nil {
			t.Errorf("DeleteNeighbor: %v", err)
		}
	})

	got, err := c.GetNeighbor(ctx, id)
	if err != nil || got.MacAddress != "00:11:22:33:44:55" || got.Origin != "manual" {
		t.Fatalf("GetNeighbor = %+v, %v", got, err)
	}

	nb.IpAddress = "10.0.2.201"
	if err := c.UpdateNeighbor(ctx, id, nb); err != nil {
		t.Fatalf("UpdateNeighbor: %v", err)
	}
	got, err = c.GetNeighbor(ctx, id)
	if err != nil || got.IpAddress != "10.0.2.201" {
		t.Fatalf("GetNeighbor after update = %+v, %v", got, err)
	}
}

package firewall

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// tcpflags_any exists since OPNsense 26.7; older versions read it back empty, so the test skips there.
func TestFilterTCPFlagsAny(t *testing.T) {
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

	id, err := c.AddFilter(ctx, &Filter{
		Enabled:           "0",
		Sequence:          "1",
		NoXMLRPCSync:      "0",
		InvertInterface:   "0",
		Quick:             "1",
		AllowOptions:      "0",
		SourceInvert:      "0",
		DestinationInvert: "0",
		Log:               "0",
		NoPfsync:          "0",
		DisableReplyTo:    "0",
		Description:       "tcpflags_any test",
		Interface:         api.SelectedMapList{"wan"},
		Action:            api.SelectedMap("pass"),
		Direction:         api.SelectedMap("in"),
		IPProtocol:        api.SelectedMap("inet"),
		Protocol:          api.SelectedMap("TCP"),
		SourceNet:         "192.0.2.10",
		DestinationNet:    "198.51.100.0/24",
		DestinationPort:   "8443",
		StateType:         api.SelectedMap("keep"),
		TCPFlagsAny:       "1",
	})
	if err != nil {
		t.Fatalf("AddFilter: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteFilter(ctx, id) })

	f, err := c.GetFilter(ctx, id)
	if err != nil {
		t.Fatalf("GetFilter: %v", err)
	}
	if f.TCPFlagsAny == "" {
		t.Skip("tcpflags_any not supported (OPNsense < 26.7)")
	}
	if f.TCPFlagsAny != "1" {
		t.Fatalf("TCPFlagsAny = %q, want 1", f.TCPFlagsAny)
	}

	f.TCPFlagsAny = "0"
	if err := c.UpdateFilter(ctx, id, f); err != nil {
		t.Fatalf("UpdateFilter: %v", err)
	}
	if f, err = c.GetFilter(ctx, id); err != nil || f.TCPFlagsAny != "0" {
		t.Fatalf("after update TCPFlagsAny = %q, err %v; want 0", f.TCPFlagsAny, err)
	}

	// Leaving the field unset must keep the stored value (omitempty), as older callers do.
	f.TCPFlagsAny = "1"
	if err := c.UpdateFilter(ctx, id, f); err != nil {
		t.Fatalf("UpdateFilter: %v", err)
	}
	f.TCPFlagsAny = ""
	if err := c.UpdateFilter(ctx, id, f); err != nil {
		t.Fatalf("UpdateFilter: %v", err)
	}
	if f, err = c.GetFilter(ctx, id); err != nil || f.TCPFlagsAny != "1" {
		t.Fatalf("after unset update TCPFlagsAny = %q, err %v; want 1", f.TCPFlagsAny, err)
	}
}

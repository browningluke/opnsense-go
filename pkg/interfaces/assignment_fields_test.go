package interfaces

import (
	"context"
	"os"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

// TestAssignmentDhcpFields round-trips the DHCP, DHCPv6 and hardware fields
// of an assignment. Requires OPNsense >= 26.7.7, like TestAssignment.
func TestAssignmentDhcpFields(t *testing.T) {
	if v := opnsenseVersion(t); versionBelow(v, 26, 7, 7) {
		t.Skipf("interfaces/assignment API needs OPNsense 26.7.7+, target runs %s", v)
	}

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

	vlanID, err := c.AddVlan(ctx, &Vlan{Description: "assign fields test", Parent: "vtnet0", Tag: "3902", Priority: "0"})
	if err != nil {
		t.Fatalf("AddVlan: %v", err)
	}
	vlan, err := c.GetVlan(ctx, vlanID)
	if err != nil {
		t.Fatalf("GetVlan: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteVlan(ctx, vlanID); err != nil {
			t.Errorf("DeleteVlan: %v", err)
		}
	})

	a := &Assignment{
		Description:       "TFTEST_FIELDS",
		Device:            api.SelectedMap(vlan.Device),
		Enable:            "1",
		Lock:              "0",
		IPv4Type:          "dhcp",
		IPv6Type:          "dhcp6",
		AliasAddress:      "192.0.2.10",
		AliasSubnet:       "24",
		DhcpHonourMtu:     "1",
		DhcpVlanPrio:      "3",
		Dhcp6IaPdLen:      "8",
		Dhcp6IaPdSendHint: "1",
		Dhcp6PrefixOnly:   "1",
		Dhcp6VlanPrio:     "3",
		Track6PrefixRange: "",
	}
	ifname, err := c.AddAssignment(ctx, a)
	if err != nil {
		t.Fatalf("AddAssignment: %v", err)
	}
	t.Cleanup(func() {
		if err := c.DeleteAssignment(ctx, ifname); err != nil {
			t.Errorf("DeleteAssignment: %v", err)
		}
	})

	got, err := c.GetAssignment(ctx, ifname)
	if err != nil {
		t.Fatalf("GetAssignment: %v", err)
	}
	if got.AliasAddress != "192.0.2.10" || got.AliasSubnet != "24" || got.DhcpHonourMtu != "1" ||
		got.DhcpVlanPrio != "3" || got.Dhcp6IaPdLen != "8" || got.Dhcp6IaPdSendHint != "1" ||
		got.Dhcp6PrefixOnly != "1" || got.Dhcp6VlanPrio != "3" {
		t.Fatalf("GetAssignment mismatch: %+v", got)
	}

	a.Dhcp6IaPdLen = "4"
	a.Dhcp6PrefixOnly = "0"
	a.DisableVlanHwFilter = "1"
	if err := c.UpdateAssignment(ctx, ifname, a); err != nil {
		t.Fatalf("UpdateAssignment: %v", err)
	}
	got, err = c.GetAssignment(ctx, ifname)
	if err != nil {
		t.Fatalf("GetAssignment after update: %v", err)
	}
	if got.Dhcp6IaPdLen != "4" || got.Dhcp6PrefixOnly != "0" || got.DisableVlanHwFilter != "1" {
		t.Fatalf("update not applied: %+v", got)
	}

	// A caller that only knows the original fields must not clear the new ones.
	old := &Assignment{Description: "TFTEST_FIELDS2", Device: a.Device, Enable: "1", Lock: "0", IPv4Type: "dhcp", IPv6Type: "dhcp6"}
	if err := c.UpdateAssignment(ctx, ifname, old); err != nil {
		t.Fatalf("UpdateAssignment (original fields only): %v", err)
	}
	got, err = c.GetAssignment(ctx, ifname)
	if err != nil {
		t.Fatalf("GetAssignment after partial update: %v", err)
	}
	if got.Description != "TFTEST_FIELDS2" || got.AliasAddress != "192.0.2.10" || got.DhcpVlanPrio != "3" ||
		got.Dhcp6IaPdLen != "4" || got.DisableVlanHwFilter != "1" || got.Dhcp6IaPdSendHint != "1" {
		t.Fatalf("partial update cleared new fields: %+v", got)
	}
}

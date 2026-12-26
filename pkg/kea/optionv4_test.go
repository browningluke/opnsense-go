package kea

import (
	"context"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func TestOptionV4(t *testing.T) {
	controller := newDdnsTestController()
	ctx := context.Background()

	option := &OptionV4{
		Code:        "43",
		Encoding:    "hex",
		Data:        "0104c0000201",
		Force:       "0",
		Description: "test option 43",
	}
	key, err := controller.AddOptionV4(ctx, option)
	if err != nil {
		t.Fatalf("Failed to add OptionV4: %v", err)
	}
	t.Logf("Added OptionV4 with key: %s", key)
	defer func() {
		if err := controller.DeleteOptionV4(ctx, key); err != nil {
			t.Errorf("Failed to delete OptionV4: %v", err)
		}
	}()

	got, err := controller.GetOptionV4(ctx, key)
	if err != nil {
		t.Fatalf("Failed to get OptionV4: %v", err)
	}
	if got.Code != "43" || got.Encoding != "hex" || got.Data != option.Data || got.Description != option.Description {
		t.Fatalf("Retrieved OptionV4 does not match: %+v", got)
	}

	// Reference the option from a subnet.
	subnet := &SubnetV4{
		Subnet:                "192.168.202.0/24",
		MatchClientId:         "1",
		OptionDataAutoCollect: "1",
		OptionData: OptionDataV4{
			DomainNameServers: api.SelectedMapList{},
			Routers:           api.SelectedMapList{"192.168.202.1"},
			NtpServers:        api.SelectedMapList{},
			TimeServers:       api.SelectedMapList{},
			DomainSearch:      api.SelectedMapListOrdered{},
		},
		Option:      &api.SelectedMapList{key},
		Description: "Test subnet for OptionV4",
	}
	subnetKey, err := controller.AddSubnetV4(ctx, subnet)
	if err != nil {
		t.Fatalf("Failed to add SubnetV4 with option: %v", err)
	}
	defer func() {
		if err := controller.DeleteSubnetV4(ctx, subnetKey); err != nil {
			t.Errorf("Failed to delete SubnetV4: %v", err)
		}
	}()
	gotSubnet, err := controller.GetSubnetV4(ctx, subnetKey)
	if err != nil {
		t.Fatalf("Failed to get SubnetV4: %v", err)
	}
	if gotSubnet.Option == nil || len(*gotSubnet.Option) != 1 || (*gotSubnet.Option)[0] != key {
		t.Fatalf("SubnetV4 option reference does not match: got %v, want [%s]", gotSubnet.Option, key)
	}

	// Reference the option from a reservation in that subnet.
	reservation := &ReservationV4{
		Subnet:     api.SelectedMap(subnetKey),
		IpAddress:  "192.168.202.10",
		HwAddress:  "aa:bb:cc:dd:ee:10",
		Option:     &api.SelectedMapList{key},
		NextServer: ptr("192.168.202.1"),
		OptionData: &OptionDataV4{
			DomainNameServers: api.SelectedMapList{"192.168.202.53"},
			Routers:           api.SelectedMapList{},
			NtpServers:        api.SelectedMapList{},
			TimeServers:       api.SelectedMapList{},
			DomainSearch:      api.SelectedMapListOrdered{},
		},
		Description: "Test reservation for OptionV4",
	}
	reservationKey, err := controller.AddReservationV4(ctx, reservation)
	if err != nil {
		t.Fatalf("Failed to add ReservationV4 with option: %v", err)
	}
	defer func() {
		if err := controller.DeleteReservationV4(ctx, reservationKey); err != nil {
			t.Errorf("Failed to delete ReservationV4: %v", err)
		}
	}()
	gotReservation, err := controller.GetReservationV4(ctx, reservationKey)
	if err != nil {
		t.Fatalf("Failed to get ReservationV4: %v", err)
	}
	if gotReservation.Option == nil || len(*gotReservation.Option) != 1 || (*gotReservation.Option)[0] != key {
		t.Fatalf("ReservationV4 option reference does not match: got %v, want [%s]", gotReservation.Option, key)
	}
	if deref(gotReservation.NextServer) != "192.168.202.1" || gotReservation.OptionData == nil || len(gotReservation.OptionData.DomainNameServers) != 1 {
		t.Fatalf("ReservationV4 next server/option data do not match: %+v", gotReservation)
	}

	// 26.7.11+ accepts a client ID or a MAC address, not both: switch to the client ID.
	reservation.HwAddress = ""
	reservation.ClientId = ptr("01:aa:bb:cc:dd:ee:10")
	if err := controller.UpdateReservationV4(ctx, reservationKey, reservation); err != nil {
		t.Fatalf("Failed to update ReservationV4 to a client ID: %v", err)
	}
	gotReservation, err = controller.GetReservationV4(ctx, reservationKey)
	if err != nil {
		t.Fatalf("Failed to get ReservationV4: %v", err)
	}
	if deref(gotReservation.ClientId) != "01:aa:bb:cc:dd:ee:10" || gotReservation.HwAddress != "" {
		t.Fatalf("ReservationV4 client ID does not match: %+v", gotReservation)
	}

	// Allocator and ping check round-trip on the same subnet. The model adds
	// ping_check in 26.7.5 and subnet_id in 26.7.2; older targets ignore them.
	v := opnsenseVersion(t)
	hasPingCheck, hasSubnetId := !versionBelow(v, 26, 7, 5), !versionBelow(v, 26, 7, 2)
	subnet.Allocator = ptr(api.SelectedMap("random"))
	if hasPingCheck {
		subnet.PingCheck = "1"
	}
	if err := controller.UpdateSubnetV4(ctx, subnetKey, subnet); err != nil {
		t.Fatalf("Failed to update SubnetV4: %v", err)
	}
	gotSubnet, err = controller.GetSubnetV4(ctx, subnetKey)
	if err != nil {
		t.Fatalf("Failed to get updated SubnetV4: %v", err)
	}
	if deref(gotSubnet.Allocator) != "random" || (hasPingCheck && gotSubnet.PingCheck != "1") {
		t.Fatalf("SubnetV4 allocator/ping_check not updated: %+v", gotSubnet)
	}

	// Lifetime, client class match and the newer option data fields.
	// The subnet match condition is 26.7.9+.
	hasSubnetMatch := !versionBelow(v, 26, 7, 9)
	subnet.ValidLifetime = "7200"
	if hasSubnetMatch {
		subnet.MatchCode = ptr(api.SelectedMap("60"))
		subnet.MatchEncoding = ptr(api.SelectedMap("string"))
		subnet.MatchData = ptr("ubnt")
	}
	subnet.OptionData.ClasslessStaticRoute = ptr("10.10.0.0/16 - 192.168.202.1")
	subnet.OptionData.V6OnlyPreferred = ptr("300")
	if err := controller.UpdateSubnetV4(ctx, subnetKey, subnet); err != nil {
		t.Fatalf("Failed to update SubnetV4 (lifetime/match): %v", err)
	}
	gotSubnet, err = controller.GetSubnetV4(ctx, subnetKey)
	if err != nil {
		t.Fatalf("Failed to get updated SubnetV4: %v", err)
	}
	if gotSubnet.ValidLifetime != "7200" || (hasSubnetMatch && (deref(gotSubnet.MatchCode) != "60" || deref(gotSubnet.MatchData) != "ubnt")) ||
		deref(gotSubnet.OptionData.ClasslessStaticRoute) == "" || deref(gotSubnet.OptionData.V6OnlyPreferred) != "300" || (hasSubnetId && gotSubnet.SubnetId == "") {
		t.Fatalf("SubnetV4 lifetime/match/option data not updated: %+v", gotSubnet)
	}

	// Match condition: only send when the client sends vendor class 60.
	option.MatchCode = "60"
	option.MatchEncoding = "string"
	option.MatchData = "ubnt"
	option.Force = "1"
	if err := controller.UpdateOptionV4(ctx, key, option); err != nil {
		t.Fatalf("Failed to update OptionV4: %v", err)
	}
	got, err = controller.GetOptionV4(ctx, key)
	if err != nil {
		t.Fatalf("Failed to get updated OptionV4: %v", err)
	}
	if got.MatchCode != "60" || got.MatchEncoding != "string" || got.MatchData != "ubnt" || got.Force != "1" {
		t.Fatalf("Updated OptionV4 does not match: %+v", got)
	}
}

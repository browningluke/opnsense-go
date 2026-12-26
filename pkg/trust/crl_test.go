package trust

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"slices"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/api"
)

func TestCrl(t *testing.T) {
	c := newController()
	ctx := context.Background()

	caID, err := c.AddCa(ctx, &Ca{
		Description: "tfacc-crl-ca",
		Action:      api.SelectedMap("internal"),
		KeyType:     api.SelectedMap("2048"),
		Digest:      api.SelectedMap("sha256"),
		Lifetime:    "3650",
		Country:     api.SelectedMap("US"),
		CommonName:  "tfacc-crl-ca",
	})
	if err != nil {
		t.Fatalf("AddCa: %v", err)
	}
	t.Cleanup(func() { _ = c.DeleteCa(ctx, caID) })
	ca, err := c.GetCa(ctx, caID)
	if err != nil {
		t.Fatalf("GetCa: %v", err)
	}

	certID, err := c.AddCert(ctx, &Cert{
		Description:        "tfacc-crl-cert",
		CaRef:              api.SelectedMap(ca.RefId),
		Action:             api.SelectedMap("internal"),
		KeyType:            api.SelectedMap("2048"),
		Digest:             api.SelectedMap("sha256"),
		CertType:           api.SelectedMap("server_cert"),
		Lifetime:           "30",
		PrivateKeyLocation: api.SelectedMap("firewall"),
		Country:            api.SelectedMap("US"),
		CommonName:         "tfacc-crl.example.com",
	})
	if err != nil {
		t.Fatalf("AddCert: %v", err)
	}
	// Registered after the CA cleanup, so it runs first.
	t.Cleanup(func() { _ = c.DeleteCert(ctx, certID) })
	cert, err := c.GetCert(ctx, certID)
	if err != nil {
		t.Fatalf("GetCert: %v", err)
	}

	res, err := c.CrlSet(ctx, ca.RefId, &Crl{
		Description:    "tfacc-crl",
		Method:         api.SelectedMap("internal"),
		Lifetime:       "30",
		RevokedReason1: api.SelectedMapList{cert.RefId},
	})
	if err != nil || res.Status != "saved" {
		t.Fatalf("CrlSet: %+v, %v", res, err)
	}
	t.Cleanup(func() { _, _ = c.CrlDel(ctx, ca.RefId) })

	got, err := c.CrlGet(ctx, ca.RefId)
	if err != nil {
		t.Fatalf("CrlGet: %v", err)
	}
	crl := got.Crl
	if crl.Description != "tfacc-crl" || crl.Method != "internal" || crl.Lifetime != "30" || crl.Serial != "1" ||
		!slices.Equal(crl.RevokedReason1, api.SelectedMapList{cert.RefId}) || len(crl.RevokedReason0) != 0 {
		t.Fatalf("crl = %+v", crl)
	}

	// The signed CRL must list the certificate's serial with reason keyCompromise (1).
	block, _ := pem.Decode([]byte(crl.Text))
	if block == nil {
		t.Fatalf("crl text is not PEM: %q", crl.Text)
	}
	rl, err := x509.ParseRevocationList(block.Bytes)
	if err != nil {
		t.Fatalf("ParseRevocationList: %v", err)
	}
	certBlock, _ := pem.Decode([]byte(cert.CrtPayload))
	if certBlock == nil {
		t.Fatalf("cert crt_payload is not PEM")
	}
	x, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		t.Fatalf("ParseCertificate: %v", err)
	}
	if len(rl.RevokedCertificateEntries) != 1 || rl.RevokedCertificateEntries[0].SerialNumber.Cmp(x.SerialNumber) != 0 ||
		rl.RevokedCertificateEntries[0].ReasonCode != 1 {
		t.Fatalf("revoked entries = %+v, want serial %s reason 1", rl.RevokedCertificateEntries, x.SerialNumber)
	}

	// Clearing the revocations re-signs the CRL with an incremented serial.
	res, err = c.CrlSet(ctx, ca.RefId, &Crl{Description: "tfacc-crl2", Method: api.SelectedMap("internal"), Lifetime: "30"})
	if err != nil || res.Status != "saved" {
		t.Fatalf("CrlSet update: %+v, %v", res, err)
	}
	got, err = c.CrlGet(ctx, ca.RefId)
	if err != nil {
		t.Fatalf("CrlGet: %v", err)
	}
	if got.Crl.Description != "tfacc-crl2" || got.Crl.Serial != "2" || len(got.Crl.RevokedReason1) != 0 {
		t.Fatalf("crl after update = %+v", got.Crl)
	}

	// A rejected write reports why.
	res, err = c.CrlSet(ctx, ca.RefId, &Crl{Description: "tfacc-crl", Method: api.SelectedMap("existing"), Text: "not a crl"})
	if err != nil || res.Status != "failed" || res.Validations["crl.text"] == "" {
		t.Fatalf("CrlSet invalid text: %+v, %v", res, err)
	}

	res, err = c.CrlDel(ctx, ca.RefId)
	if err != nil || res.Status != "deleted" {
		t.Fatalf("CrlDel: %+v, %v", res, err)
	}
	// Without a CRL, get answers the form defaults with an empty description.
	got, err = c.CrlGet(ctx, ca.RefId)
	if err != nil {
		t.Fatalf("CrlGet after delete: %v", err)
	}
	if got.Crl.Description != "" || got.Crl.Serial != "0" {
		t.Fatalf("crl after delete = %+v", got.Crl)
	}
}

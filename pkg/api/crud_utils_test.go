package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/browningluke/opnsense-go/pkg/errs"
)

func TestGetNotFound(t *testing.T) {
	type user struct {
		Name string `json:"name"`
	}
	cases := []struct {
		name     string
		body     string
		want     string
		notFound bool
	}{
		{"found", `{"user":{"name":"alice","otp_uri":""}}`, "alice", false},
		{"no monad", `[]`, "", true},
		{"only keys outside the model", `{"user":{"otp_uri":""}}`, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()

			c := NewClient(Options{Uri: srv.URL, APIKey: "k", APISecret: "s", MaxRetries: 1, MinBackoff: 1, MaxBackoff: 1})
			got, err := Get(c, context.Background(), ReqOpts{GetEndpoint: "/auth/user/get", Monad: "user"}, &user{}, "id")
			var nf *errs.NotFoundError
			if errors.As(err, &nf) != tc.notFound {
				t.Fatalf("err = %v, want not found %v", err, tc.notFound)
			}
			if !tc.notFound && got.Name != tc.want {
				t.Fatalf("name = %q, want %q", got.Name, tc.want)
			}
		})
	}
}

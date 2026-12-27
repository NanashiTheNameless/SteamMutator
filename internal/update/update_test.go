package update

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLatest(t *testing.T) {
	commit := strings.Repeat("a1", 20)
	valid := strings.Repeat("0", 64) + "  steammutator-" + commit + ".tar.gz\n"
	for body, want := range map[string]string{
		valid:                        commit,
		"<html>login required":       "",
		"":                           "",
		valid + "something else\n":   "",
		strings.Repeat("0", 64) + "": "",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, body)
		}))
		got, err := Latest(srv.URL)
		srv.Close()
		if got != want || (err == nil) != (want != "") {
			t.Errorf("%q: got %q, %v", body, got, err)
		}
	}
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	if _, err := Latest(srv.URL); err == nil {
		t.Error("missing manifest accepted")
	}
}

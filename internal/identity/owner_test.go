package identity

import (
	"net/http"
	"testing"
)

func TestOwnerBinding(t *testing.T) {
	o := Owner{Host: "app.example.invalid", Subject: "fixture_owner", WebClient: "123-web.apps.googleusercontent.com", IOSClient: "123-ios.apps.googleusercontent.com"}
	id, err := o.LedgerID()
	if err != nil || len(id) != 36 || id[14] != '8' {
		t.Fatal("owner id")
	}
	s, err := o.Sessions(http.NotFoundHandler())
	if err != nil || s.web.subject != o.Subject || s.ios.subject != o.Subject || s.ios.audience != o.WebClient || s.ios.presenter != o.IOSClient {
		t.Fatal("provider config")
	}
	rotated := o
	rotated.WebClient = "123-web2.apps.googleusercontent.com"
	if next, e := rotated.LedgerID(); e != nil || id != next {
		t.Fatal("rotation changed owner")
	}
	rotated.Subject = "other"
	if next, e := rotated.LedgerID(); e != nil || id == next {
		t.Fatal("shared ledger")
	}
	for _, bad := range []Owner{
		{}, {o.Host, "", o.WebClient, o.IOSClient}, {o.Host, "user@example.invalid", o.WebClient, o.IOSClient},
		{"app.local", o.Subject, o.WebClient, o.IOSClient},
		{"app.localhost", o.Subject, o.WebClient, o.IOSClient},
		{"https://app.example.invalid", o.Subject, o.WebClient, o.IOSClient},
		{o.Host, o.Subject, o.WebClient, o.WebClient}, {o.Host, o.Subject, "demo", o.IOSClient},
	} {
		if _, e := bad.LedgerID(); e != ErrDenied {
			t.Fatal("invalid binding")
		}
		if _, e := bad.Sessions(http.NotFoundHandler()); e != ErrDenied {
			t.Fatal("invalid provider")
		}
	}
}

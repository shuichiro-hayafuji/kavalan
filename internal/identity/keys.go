package identity

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/shuichiro-hayafuji/kavalan/internal/identity/keyfeed"
)

// 本人用のAPIには外部ネットワークを渡さない。信頼する公開鍵配信元の
// 専用ソケットを読み取り専用でマウントし、受信した認証情報は転送しない。
const keySocket = keyfeed.Socket
const maxKeyBytes = keyfeed.MaxBytes

type keySource struct {
	transport *http.Transport
	microsoft bool
}

func localKeys(path string) *keySource {
	return &keySource{transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", path)
		},
		DisableCompression:     true,
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 8192,
		ResponseHeaderTimeout:  4 * time.Second,
	}}
}

func (k *keySource) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		r.Body.Close()
		return nil, ErrDenied
	}
	target, local := certificates, "http://keys.local/keys"
	if k.microsoft {
		target, local = keyfeed.MicrosoftURL, "http://keys.local"+keyfeed.MicrosoftPath
	}
	if r.Method != http.MethodGet || r.URL.String() != target {
		return nil, ErrDenied
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, local, nil)
	if err != nil {
		return nil, ErrDenied
	}
	res, err := k.transport.RoundTrip(req)
	if err != nil {
		return nil, ErrDenied
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, ErrDenied
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxKeyBytes+1))
	if err != nil || len(raw) > maxKeyBytes || !json.Valid(raw) {
		return nil, ErrDenied
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewReader(raw)), ContentLength: int64(len(raw)), Request: r}, nil
}

// 鍵のキャッシュ期限は配信側で管理する。検証ごとに配信中の鍵を
// 照会し、以前の検証で使った鍵をAPI側で無期限に保持しない。
type loginKeys struct {
	client *http.Client
	url    string
}

func (k loginKeys) VerifySignature(ctx context.Context, raw string) ([]byte, error) {
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), k.client), k.url)
	return keys.VerifySignature(ctx, raw)
}

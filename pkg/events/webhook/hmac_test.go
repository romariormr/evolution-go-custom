package webhook_producer

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestWebhookHMACSignature(t *testing.T) {
	var gotSig, gotTs string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Webhook-Signature")
		gotTs = r.Header.Get("X-Webhook-Timestamp")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(200)
	}))
	defer srv.Close()

	os.Setenv("WEBHOOK_HMAC_SECRET", "segredo-de-teste")
	defer os.Unsetenv("WEBHOOK_HMAC_SECRET")
	p := testProducer(newMem(), DeliveryLogOff)
	body := []byte(`{"event":"Message","data":{"x":1}}`)
	if res := p.send(srv.URL, body); res.err != nil {
		t.Fatalf("envio falhou: %v", res.err)
	}
	if gotTs == "" || gotSig == "" {
		t.Fatalf("headers de assinatura ausentes: ts=%q sig=%q", gotTs, gotSig)
	}
	// conferência como o destino faria
	mac := hmac.New(sha256.New, []byte("segredo-de-teste"))
	mac.Write([]byte(gotTs + "."))
	mac.Write(gotBody)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(gotSig), []byte(want)) {
		t.Fatalf("assinatura não confere: got %s want %s", gotSig, want)
	}
}

func TestWebhookWithoutSecretHasNoSignature(t *testing.T) {
	var gotSig string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Webhook-Signature")
		w.WriteHeader(200)
	}))
	defer srv.Close()
	os.Unsetenv("WEBHOOK_HMAC_SECRET")
	p := testProducer(newMem(), DeliveryLogOff)
	if res := p.send(srv.URL, []byte(`{}`)); res.err != nil {
		t.Fatalf("envio falhou: %v", res.err)
	}
	if gotSig != "" {
		t.Fatalf("sem segredo não deveria assinar, veio %q", gotSig)
	}
}

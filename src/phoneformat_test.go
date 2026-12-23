//go:build !console

package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// signFormat: the phone's own header, "ts:sig", over the format path.
func signFormat(body []byte, ts int64) string {
	mac := hmac.New(sha256.New, syncSubkey(syncKeyBytes(), "http"))
	mac.Write([]byte("POST\n/api/phone/format\n" + strconv.FormatInt(ts, 10) + "\n"))
	mac.Write(body)
	return strconv.FormatInt(ts, 10) + ":" + hex.EncodeToString(mac.Sum(nil))
}

func TestPhoneFormatChangesTheOneStoredValue(t *testing.T) {
	withDataDir(t)
	body := []byte(`{"format":"blue"}`)
	req := httptest.NewRequest("POST", "/api/phone/format", strings.NewReader(string(body)))
	req.Header.Set("X-Munshi-Auth", signFormat(body, time.Now().Unix()))
	rec := httptest.NewRecorder()
	phoneFormatHandler(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"saved":true`) {
		t.Fatalf("not saved: %s", rec.Body.String())
	}
	// the value the PC reads is the one the phone set - one value, not two
	if got := loadSpiceProfileFor(lastKnownCompany()).InvFormat; got != "blue" {
		t.Fatalf("stored format = %q, want blue", got)
	}
}

func TestPhoneFormatRefusesWhatItDoesNotKnow(t *testing.T) {
	withDataDir(t)
	body := []byte(`{"format":"gold"}`)
	req := httptest.NewRequest("POST", "/api/phone/format", strings.NewReader(string(body)))
	req.Header.Set("X-Munshi-Auth", signFormat(body, time.Now().Unix()))
	rec := httptest.NewRecorder()
	phoneFormatHandler(rec, req)
	if rec.Code == 200 {
		t.Fatalf("an unknown format was accepted: %s", rec.Body.String())
	}
	if got := loadSpiceProfileFor(lastKnownCompany()).InvFormat; got != "" {
		t.Fatalf("an unknown format was stored: %q", got)
	}
}

func TestPhoneFormatNeedsThePhoneSignature(t *testing.T) {
	withDataDir(t)
	body := []byte(`{"format":"pre"}`)
	req := httptest.NewRequest("POST", "/api/phone/format", strings.NewReader(string(body)))
	req.Header.Set("X-Munshi-Auth", "1:deadbeef")
	rec := httptest.NewRecorder()
	phoneFormatHandler(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a request without the phone's signature was let through: %d", rec.Code)
	}
	if got := loadSpiceProfileFor(lastKnownCompany()).InvFormat; got != "" {
		t.Fatalf("an unsigned request changed the format: %q", got)
	}
}

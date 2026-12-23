//go:build !console

package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"testing"
)

func writeFixtureKey(t *testing.T, dir, tokenURL string) error {
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}
	b, err := x509.MarshalPKCS8PrivateKey(rk)
	if err != nil {
		return err
	}
	pemKey := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b})
	kb, _ := json.Marshal(map[string]string{
		"project_id": "fixture", "client_email": "fixture@fixture.iam.gserviceaccount.com",
		"private_key": string(pemKey), "token_uri": tokenURL + "/token",
	})
	return os.WriteFile(dir+"/key.json", kb, 0600)
}

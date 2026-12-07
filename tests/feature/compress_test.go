package feature_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"app/models"
	"app/services"
	"app/tests"
)

func TestJSONResponsesAreCompressedWhenTheClientAsks(t *testing.T) {
	client := tests.New(t)

	// Enough rows that the body passes the middleware's size threshold.
	claims := make([]models.Claim, 0, 80)
	for index := range 80 {
		claims = append(claims, models.Claim{
			DropID:   fmt.Sprintf("drop-%d", index),
			DropName: fmt.Sprintf("Drop %d", index),
			Game:     "Game",
			Rewards:  "Reward",
		})
	}

	if err := services.From(client.Context()).Miner.StoreClaims(client.Context(), defaultAccountID(t, client), claims); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	response := client.WithHeader("Accept-Encoding", "gzip").GetJSON("/api/claims?limit=80").AssertOK()
	if response.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", response.Header.Get("Content-Encoding"))
	}

	reader, err := gzip.NewReader(strings.NewReader(response.Body))
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}

	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("gunzip: %v", err)
	}

	var payload struct {
		Claims []models.Claim `json:"claims"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		t.Fatalf("decompressed body is not JSON: %v", err)
	}

	if len(payload.Claims) != len(claims) {
		t.Fatalf("decompressed claims = %d, want %d", len(payload.Claims), len(claims))
	}

	// Without the header the response stays readable as-is.
	plainResponse := client.GetJSON("/api/claims?limit=80").AssertOK()
	if encoding := plainResponse.Header.Get("Content-Encoding"); encoding != "" {
		t.Fatalf("Content-Encoding = %q without Accept-Encoding, want none", encoding)
	}

	if !bytes.HasPrefix([]byte(plainResponse.Body), []byte("{")) {
		t.Fatalf("uncompressed body does not start with JSON: %.20s", plainResponse.Body)
	}
}

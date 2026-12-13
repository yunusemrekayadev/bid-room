package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	cedarCode  = "test-blue-cedar-code-2026"
	quillCode  = "test-quill-works-code-2026"
	reviewCode = "test-review-committee-2026"
)

func requestID() string {
	var token [16]byte
	_, _ = rand.Read(token[:])
	s := hex.EncodeToString(token[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

func vault(t *testing.T) Vault {
	t.Helper()
	key, err := NewVault(strings.Repeat("c7", 32))
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func credentials(t *testing.T) []Credential {
	t.Helper()
	values, err := NewCredentials(cedarCode, quillCode, reviewCode)
	if err != nil {
		t.Fatal(err)
	}
	return values
}

func example() Bid {
	return Bid{RequestID: requestID(), Amount: 1228735, LeadDays: 19, Summary: "Confidential modular storage specification."}
}

func call(handler http.Handler, method, path, code string, data any) *httptest.ResponseRecorder {
	var body []byte
	if data != nil {
		body, _ = json.Marshal(data)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if code != "" {
		req.Header.Set("Authorization", "Bearer "+code)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	return response
}

func TestRoleChecksRejectCrossRoleAccess(t *testing.T) {
	handler := (API{Credentials: credentials(t)}).Handler()
	for _, item := range []struct {
		method, path, code string
		status             int
	}{
		{"GET", "/v1/session", "", 401},
		{"GET", "/v1/session", cedarCode, 200},
		{"GET", "/v1/tenders/atlas-2026/review", cedarCode, 403},
		{"GET", "/v1/tenders/atlas-2026/receipt", reviewCode, 403},
		{"POST", "/v1/tenders/atlas-2026/bids", reviewCode, 403},
	} {
		response := call(handler, item.method, item.path, item.code, nil)
		if response.Code != item.status || response.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("expected %d, got %d", item.status, response.Code)
		}
	}
	if _, err := NewCredentials(cedarCode, cedarCode, reviewCode); err == nil {
		t.Fatal("duplicate code accepted")
	}
}

func TestDeadlineIsExclusive(t *testing.T) {
	cutoff := time.Date(2026, 12, 14, 9, 30, 0, 0, time.UTC)
	if !isOpen(cutoff, cutoff.Add(-time.Microsecond)) || isOpen(cutoff, cutoff) || isOpen(cutoff, cutoff.Add(time.Microsecond)) {
		t.Fatal("deadline is not an exclusive submission boundary")
	}
}

func TestAuthenticatedEncryptionAndExactReplayFingerprint(t *testing.T) {
	v := vault(t)
	bid := example()
	tags := associated("atlas-2026", "cedar", bid.RequestID)
	first, hash, err := v.seal(bid, tags)
	if err != nil {
		t.Fatal(err)
	}
	second, again, err := v.seal(bid, tags)
	if err != nil || bytes.Equal(first, second) || !bytes.Equal(hash, again) {
		t.Fatalf("nonce or fingerprint behavior is incorrect: %v", err)
	}
	if bytes.Contains(first, []byte(bid.Summary)) {
		t.Fatal("ciphertext leaks bid text")
	}
	if _, err = v.open(first, associated("atlas-2026", "quill", bid.RequestID)); err == nil {
		t.Fatal("wrong identity decrypted bid")
	}
	if decoded, err := v.open(first, tags); err != nil || decoded != bid {
		t.Fatal(decoded, err)
	}
	first[len(first)-1] ^= 1
	if _, err = v.open(first, tags); err == nil {
		t.Fatal("tampered ciphertext was accepted")
	}
}

func fixture(t *testing.T) Store {
	t.Helper()
	if os.Getenv("BID_INTEGRATION") != "1" {
		t.Skip("run Compose verification with PostgreSQL")
	}
	owner, err := pgxpool.New(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	schema := "test_" + strings.ReplaceAll(requestID(), "-", "")
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err = owner.Exec(t.Context(), "CREATE SCHEMA "+quoted); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := owner.Exec(ctx, "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	config, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, path := range []string{"/fixtures/schema.sql", "/fixtures/seed.sql"} {
		sql, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(t.Context(), string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	return Store{DB: pool, Vault: vault(t)}
}

func TestPrivateReceiptsAndCommitteeOpeningAgainstPostgres(t *testing.T) {
	store := fixture(t)
	handler := (API{Store: store, Credentials: credentials(t)}).Handler()
	path := "/v1/tenders/atlas-2026"
	bid := example()

	result := call(handler, "POST", path+"/bids", cedarCode, bid)
	if result.Code != 201 || strings.Contains(result.Body.String(), bid.Summary) {
		t.Fatalf("bad public receipt: %d %s", result.Code, result.Body.String())
	}
	var receipt Receipt
	if err := json.Unmarshal(result.Body.Bytes(), &receipt); err != nil || receipt.ID != bid.RequestID {
		t.Fatal(receipt, err)
	}
	for _, code := range []string{cedarCode, quillCode, reviewCode, ""} {
		response := call(handler, "GET", path+"/review", code, nil)
		if response.Code < 400 || strings.Contains(response.Body.String(), bid.Summary) {
			t.Fatal(response.Code)
		}
	}
	other := call(handler, "GET", path+"/receipt", quillCode, nil)
	if other.Code != 200 || strings.TrimSpace(other.Body.String()) != "null" {
		t.Fatalf("another bidder can inspect receipt: %d %s", other.Code, other.Body.String())
	}
	var ciphertext []byte
	if err := store.DB.QueryRow(t.Context(), "SELECT ciphertext FROM sealed_bid WHERE id = $1", receipt.ID).Scan(&ciphertext); err != nil ||
		bytes.Contains(ciphertext, []byte(bid.Summary)) {
		t.Fatalf("confidential values not persisted as ciphertext: %v", err)
	}
	if _, err := store.DB.Exec(t.Context(), "UPDATE tender SET closes_at = clock_timestamp() WHERE id = 'atlas-2026'"); err != nil {
		t.Fatal(err)
	}
	review := call(handler, "GET", path+"/review", reviewCode, nil)
	var proposals []Proposal
	if err := json.Unmarshal(review.Body.Bytes(), &proposals); review.Code != 200 || err != nil || len(proposals) != 1 ||
		proposals[0].Summary != bid.Summary || proposals[0].Amount != bid.Amount {
		t.Fatalf("review did not decrypt the accepted proposal: %d %s", review.Code, review.Body.String())
	}
	if late := call(handler, "POST", path+"/bids", quillCode, example()); late.Code != 409 ||
		!strings.Contains(late.Body.String(), "deadline_passed") {
		t.Fatal(late.Code, late.Body.String())
	}
	if again := call(handler, "POST", path+"/bids", cedarCode, bid); again.Code != 200 || again.Body.String() != result.Body.String() {
		t.Fatal("retry did not return the original receipt after closing")
	}
	var count int
	if err := store.DB.QueryRow(t.Context(), "SELECT count(*) FROM audit_event WHERE tender_id = 'atlas-2026'").Scan(&count); err != nil || count != 2 {
		t.Fatal("expected one submission event and one access event", count, err)
	}
}

func TestBlockedTransactionRechecksDeadlineAfterTakingTheLock(t *testing.T) {
	store := fixture(t)
	lock, err := store.DB.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(t.Context())
	if _, err = lock.Exec(t.Context(), "UPDATE tender SET closes_at = clock_timestamp() + interval '100 milliseconds' WHERE id = 'atlas-2026'"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, _, err := store.Submit(t.Context(), "atlas-2026", "cedar", example())
		result <- err
	}()
	time.Sleep(160 * time.Millisecond)
	if err = lock.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = <-result; !errors.Is(err, ErrClosed) {
		t.Fatalf("expected late submission to be rejected: %v", err)
	}
}

func TestConcurrentSubmissionsReturnOneReceipt(t *testing.T) {
	store := fixture(t)
	bid := example()
	type outcome struct {
		receipt Receipt
		created bool
		err     error
	}
	results := make(chan outcome, 8)
	for range 8 {
		go func() {
			receipt, created, err := store.Submit(t.Context(), "atlas-2026", "cedar", bid)
			results <- outcome{receipt, created, err}
		}()
	}
	var created int
	var acceptedAt time.Time
	for range 8 {
		result := <-results
		if result.err != nil || result.receipt.ID != bid.RequestID {
			t.Fatal(result)
		}
		if acceptedAt.IsZero() {
			acceptedAt = result.receipt.Received
		}
		if !acceptedAt.Equal(result.receipt.Received) {
			t.Fatal("entire receipt must be preserved")
		}
		if result.created {
			created++
		}
	}
	if created != 1 {
		t.Fatal("expected one stored proposal", created)
	}
	bid.Amount++
	if _, _, err := store.Submit(t.Context(), "atlas-2026", "cedar", bid); !errors.Is(err, ErrRepeat) {
		t.Fatal("different contents were accepted under original request ID", err)
	}
}

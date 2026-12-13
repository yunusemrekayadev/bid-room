package api

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid  = errors.New("invalid_proposal")
	ErrMissing  = errors.New("tender_not_found")
	ErrClosed   = errors.New("deadline_passed")
	ErrLocked   = errors.New("review_locked")
	ErrRepeat   = errors.New("bid_already_received")
	ErrDenied   = errors.New("forbidden")
	uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

type Actor struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

type Credential struct {
	Actor Actor
	Hash  [32]byte
}

func NewCredentials(cedar, quill, reviewer string) ([]Credential, error) {
	values := []string{cedar, quill, reviewer}
	actors := []Actor{{"cedar", "bidder"}, {"quill", "bidder"}, {"reviewer", "reviewer"}}
	used := make(map[string]bool)
	result := make([]Credential, 0, len(actors))
	for index, code := range values {
		if len(code) < 24 || len(code) > 256 || strings.IndexFunc(code, unicode.IsSpace) >= 0 || used[code] {
			return nil, errors.New("configure distinct access codes of 24 to 256 bytes")
		}
		used[code] = true
		result = append(result, Credential{actors[index], sha256.Sum256([]byte(code))})
	}
	return result, nil
}

func authenticate(credentials []Credential, authorization string) Actor {
	code, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok || len(code) > 256 {
		return Actor{}
	}
	hash := sha256.Sum256([]byte(code))
	var found Actor
	for _, credential := range credentials {
		if subtle.ConstantTimeCompare(hash[:], credential.Hash[:]) == 1 {
			found = credential.Actor
		}
	}
	return found
}

type Bid struct {
	RequestID string `json:"request_id"`
	Amount    int64  `json:"amount_minor"`
	LeadDays  int    `json:"lead_days"`
	Summary   string `json:"summary"`
}

func (input Bid) normalize() (Bid, error) {
	input.RequestID = strings.ToLower(input.RequestID)
	input.Summary = strings.TrimSpace(input.Summary)
	length := utf8.RuneCountInString(input.Summary)
	if !uuidPattern.MatchString(input.RequestID) || input.Amount < 100 || input.Amount > 10_000_000_000 ||
		input.LeadDays < 1 || input.LeadDays > 365 || length < 10 || length > 1200 {
		return Bid{}, ErrInvalid
	}
	for _, character := range input.Summary {
		if unicode.IsControl(character) && character != '\n' && character != '\t' && character != '\r' {
			return Bid{}, ErrInvalid
		}
	}
	return input, nil
}

func isOpen(deadline, now time.Time) bool { return now.Before(deadline) }

type Vault struct {
	aead    cipher.AEAD
	hmacKey []byte
}

func NewVault(hexKey string) (Vault, error) {
	key, err := hex.DecodeString(hexKey)
	if err != nil || len(key) != 32 {
		return Vault{}, errors.New("BID_MASTER_KEY must be a 32-byte key in hexadecimal")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return Vault{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return Vault{}, err
	}
	derive := hmac.New(sha256.New, key)
	derive.Write([]byte("bid-room-receipts-v1"))
	return Vault{aead, derive.Sum(nil)}, nil
}

func (v Vault) fingerprint(data, context []byte) []byte {
	h := hmac.New(sha256.New, v.hmacKey)
	h.Write(context)
	h.Write([]byte{0})
	h.Write(data)
	return h.Sum(nil)
}

func associated(tender, bidder, id string) []byte {
	return []byte(tender + "\x00" + bidder + "\x00" + id)
}

func (v Vault) seal(bid Bid, context []byte) ([]byte, []byte, error) {
	payload, err := json.Marshal(bid)
	if err != nil {
		return nil, nil, err
	}
	return v.aead.Seal(nil, nil, payload, context), v.fingerprint(payload, context), nil
}

func (v Vault) open(ciphertext, context []byte) (Bid, error) {
	data, err := v.aead.Open(nil, nil, ciphertext, context)
	var bid Bid
	if err != nil {
		return bid, err
	}
	err = json.Unmarshal(data, &bid)
	return bid, err
}

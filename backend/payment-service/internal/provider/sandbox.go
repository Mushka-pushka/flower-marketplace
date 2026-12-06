// Package provider contains the payment gateway. The sandbox implementation imitates a real
// provider: it validates cards, takes time to respond and approves or declines by test card.
package provider

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	mrand "math/rand/v2"
	"strconv"
	"strings"
	"time"
)

// Card holds the card details of one payment attempt. It must never be logged or stored.
type Card struct {
	Number   string
	ExpMonth int
	ExpYear  int
	CVC      string
}

// CardError is a problem with the entered card data, as opposed to a decline by the bank.
type CardError struct {
	Code    string
	Message string
}

func (e *CardError) Error() string { return e.Message }

// ChargeRequest is a request to take money from a card.
type ChargeRequest struct {
	Reference string // payment ID, for the provider's records
	Amount    float64
	Currency  string
	Card      Card
}

// ChargeResult is the outcome of a charge. A decline is a normal result, not an error.
type ChargeResult struct {
	Approved       bool
	TransactionID  string
	CardBrand      string
	CardLast4      string
	FailureCode    string
	FailureMessage string
}

type decline struct{ code, message string }

// Test cards that are always declined, with the reason.
var declinedCards = map[string]decline{
	"4000000000000002": {"card_declined", "Банк отклонил операцию"},
	"4000000000009995": {"insufficient_funds", "Недостаточно средств на карте"},
	"4000000000000069": {"expired_card", "Срок действия карты истёк"},
	"4000000000000127": {"invalid_cvc", "Неверный код CVC"},
}

// Test cards that are always approved.
var approvedCards = map[string]bool{
	"4242424242424242": true, // Visa
	"5555555555554444": true, // Mastercard
	"2202000000000002": true, // Mir
}

// Sandbox is the fake payment gateway.
type Sandbox struct {
	successRate float64
	latency     time.Duration
}

// NewSandbox creates a Sandbox. successRate is the share of ordinary cards that are approved.
func NewSandbox(successRate float64, latency time.Duration) *Sandbox {
	return &Sandbox{successRate: successRate, latency: latency}
}

// ValidateCard checks the entered card data the way a payment form would.
func ValidateCard(c Card, now time.Time) error {
	number, ok := normalizeNumber(c.Number)
	if !ok || len(number) < 13 || len(number) > 19 || !luhnValid(number) {
		return &CardError{"invalid_number", "Номер карты указан неверно"}
	}
	if c.ExpMonth < 1 || c.ExpMonth > 12 {
		return &CardError{"invalid_expiry", "Срок действия карты указан неверно"}
	}
	year := c.ExpYear
	if year < 100 {
		year += 2000
	}
	if year > now.Year()+20 {
		return &CardError{"invalid_expiry", "Срок действия карты указан неверно"}
	}
	if year < now.Year() || (year == now.Year() && c.ExpMonth < int(now.Month())) {
		return &CardError{"expired_card", "Срок действия карты истёк"}
	}
	if len(c.CVC) != 3 || !allDigits(c.CVC) {
		return &CardError{"invalid_cvc", "Код CVC должен состоять из 3 цифр"}
	}
	return nil
}

// Charge takes money from the card. The card must already be validated with ValidateCard.
// It returns an error only if the gateway could not be reached (here: the context ended).
func (s *Sandbox) Charge(ctx context.Context, req ChargeRequest) (ChargeResult, error) {
	if err := s.wait(ctx); err != nil {
		return ChargeResult{}, err
	}

	number, ok := normalizeNumber(req.Card.Number)
	if !ok || len(number) < 4 {
		return ChargeResult{}, errors.New("card must be validated before charging")
	}
	result := ChargeResult{CardBrand: brandOf(number), CardLast4: number[len(number)-4:]}

	if d, found := declinedCards[number]; found {
		result.FailureCode, result.FailureMessage = d.code, d.message
		return result, nil
	}
	if approvedCards[number] || mrand.Float64() < s.successRate {
		result.Approved = true
		result.TransactionID = newID("txn_sbx_")
		return result, nil
	}
	result.FailureCode, result.FailureMessage = "card_declined", "Банк отклонил операцию"
	return result, nil
}

// Refund returns the money of an approved charge and gives the refund ID.
func (s *Sandbox) Refund(ctx context.Context, transactionID string, _ float64) (string, error) {
	if transactionID == "" {
		return "", errors.New("transaction ID is required")
	}
	if err := s.wait(ctx); err != nil {
		return "", err
	}
	return newID("rfn_sbx_"), nil
}

func (s *Sandbox) wait(ctx context.Context) error {
	if s.latency <= 0 {
		return ctx.Err()
	}
	select {
	case <-time.After(s.latency):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// normalizeNumber strips the separators users type and reports whether only digits remain.
func normalizeNumber(raw string) (string, bool) {
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
		default:
			return "", false
		}
	}
	return b.String(), b.Len() > 0
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// luhnValid implements the Luhn checksum used by card numbers.
func luhnValid(number string) bool {
	sum := 0
	double := false
	for i := len(number) - 1; i >= 0; i-- {
		d := int(number[i] - '0')
		if double {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

func brandOf(number string) string {
	if strings.HasPrefix(number, "4") {
		return "visa"
	}
	if len(number) >= 4 {
		p4, _ := strconv.Atoi(number[:4])
		p2 := p4 / 100
		switch {
		case p4 >= 2200 && p4 <= 2204:
			return "mir"
		case p2 >= 51 && p2 <= 55, p4 >= 2221 && p4 <= 2720:
			return "mastercard"
		}
	}
	return "unknown"
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

package model

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

var ErrInvalidEnrollmentPayment = errors.New("payment requires a receipt number, payment date, non-negative amount (up to two decimal places), payment method and payer")
var ErrInvalidEnrollmentPaymentStatus = errors.New("payment status must match the total payable and payment amount")
var ErrInvalidCoveredDependants = errors.New("dependants_covered must be a non-negative integer")
var paymentAmountPattern = regexp.MustCompile(`^\d{1,12}(\.\d{1,2})?$`)

// EnrollmentPayment records the invoice status and any money received at enrollment.
type EnrollmentPayment struct {
	TotalAmountPayable json.Number `json:"total_amount_payable"`
	PaymentStatus      string      `json:"payment_status"`
	DependantsCovered  int         `json:"dependants_covered"`
	ReceiptNumber      string      `json:"receipt_number"`
	PaymentReference   string      `json:"payment_reference"`
	PaymentDate        string      `json:"payment_date"`
	PaymentAmount      json.Number `json:"payment_amount"`
	PaymentMethod      string      `json:"payment_method"`
	PaidBy             string      `json:"paid_by"`
	// WaiverReason is required when PaymentStatus is WAIVED and kept on the invoice.
	WaiverReason string `json:"waiver_reason"`
}

// ErrWaiverReasonRequired means a waived premium was sent without a reason.
var ErrWaiverReasonRequired = errors.New("waiver_reason is required (at most 500 characters) when the premium is waived")

func (p *EnrollmentPayment) Validate() error {
	if p == nil {
		return ErrInvalidEnrollmentPayment
	}
	p.ReceiptNumber = strings.TrimSpace(p.ReceiptNumber)
	p.PaymentReference = strings.TrimSpace(p.PaymentReference)
	p.PaymentMethod = strings.TrimSpace(p.PaymentMethod)
	p.PaidBy = strings.TrimSpace(p.PaidBy)
	_, err := time.Parse("2006-01-02T15:04", p.PaymentDate)
	if p.DependantsCovered < 0 || p.DependantsCovered > 2147483647 {
		return ErrInvalidCoveredDependants
	}
	if !paymentAmountPattern.MatchString(p.TotalAmountPayable.String()) {
		return ErrInvalidEnrollmentPayment
	}
	switch p.PaymentStatus {
	case "WAIVED", "UNPAID":
		p.WaiverReason = strings.TrimSpace(p.WaiverReason)
		if p.PaymentStatus == "WAIVED" && (p.WaiverReason == "" || len(p.WaiverReason) > 500) {
			return ErrWaiverReasonRequired
		}
		if p.PaymentAmount == "" {
			p.PaymentAmount = "0"
		}
		amount, _ := p.PaymentAmount.Float64()
		if !paymentAmountPattern.MatchString(p.PaymentAmount.String()) || amount != 0 {
			return ErrInvalidEnrollmentPaymentStatus
		}
		return nil
	case "PAID":
		amount, _ := p.PaymentAmount.Float64()
		if amount == 0 {
			return ErrInvalidEnrollmentPaymentStatus
		}
	case "", "PARTIALLY_PAID":
	default:
		return ErrInvalidEnrollmentPaymentStatus
	}
	if err != nil || p.ReceiptNumber == "" || len(p.ReceiptNumber) > 255 || len(p.PaymentReference) > 255 || p.PaymentMethod == "" || len(p.PaymentMethod) > 100 || p.PaidBy == "" || len(p.PaidBy) > 255 || !paymentAmountPattern.MatchString(p.PaymentAmount.String()) {
		return ErrInvalidEnrollmentPayment
	}
	return nil
}

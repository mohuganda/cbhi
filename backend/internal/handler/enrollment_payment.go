package handler

import (
	"errors"
	"github.com/moh-uganda/cbhi/backend/internal/model"
	"github.com/moh-uganda/cbhi/backend/internal/repository"
	"net/http"
)

func writeEnrollmentPaymentError(w http.ResponseWriter, err error) bool {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, repository.ErrDuplicateReceipt), errors.Is(err, repository.ErrDependantLimitReached):
		status = http.StatusConflict
	case errors.Is(err, model.ErrInvalidCoveredDependants), errors.Is(err, repository.ErrTooManyCoveredDependants), errors.Is(err, model.ErrInvalidEnrollmentPayment), errors.Is(err, model.ErrInvalidEnrollmentPaymentStatus), errors.Is(err, repository.ErrEnrollmentPremiumUnavailable), errors.Is(err, repository.ErrEnrollmentOverpayment), repository.IsCoverPeriodError(err):
	default:
		return false
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
	return true
}

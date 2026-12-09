package repository

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/moh-uganda/cbhi/backend/internal/model"
)

var ErrEncounterNotFound = errors.New("encounter not found")
var ErrEncounterNotInProgress = errors.New("encounter is not in progress")
var ErrServiceNotCovered = errors.New("service is not covered by this encounter policy")
var ErrServiceLimitExceeded = errors.New("service limit would be exceeded")
var ErrAuthorizationRequired = errors.New("authorization number is required for this service")
var ErrEncounterNotCompleted = errors.New("invoice is available only after the encounter is completed")

func (r *EncounterRepository) CurrentByMember(ctx context.Context, memberNumber string) (*model.EncounterDetails, error) {
	item := &model.EncounterDetails{}
	err := r.db.QueryRow(ctx, `SELECT service_encounter.id, service_encounter.encounter_number,
		service_encounter.policy_member_id, service_encounter.provider_id, organisation_unit_hierrachy.org_unit_name,
		service_encounter.encounter_type, service_encounter.encounter_date,
		service_encounter.started_at, service_encounter.completed_at, service_encounter.status,
		service_encounter.notes, service_encounter.created_at, service_encounter.created_by,
		service_encounter.copayment_amount, service_encounter.copayment_method, service_encounter.copayment_receipt_number,
		member.id, member.number, CONCAT_WS(' ', member.first_name, member.last_name),
		policy.id, policy.policy_code, policy.name
		FROM service_encounter
		JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		JOIN member ON member.id = policy_member.member_id
		JOIN policy ON policy.id = policy_member.policy_id
		JOIN provider ON provider.id = service_encounter.provider_id
		JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = provider.organisation_unit_id
		WHERE member.is_current=TRUE AND service_encounter.is_current=TRUE AND member.number = $1 AND service_encounter.encounter_date = CURRENT_DATE
		ORDER BY CASE service_encounter.status WHEN 'IN_PROGRESS' THEN 0 ELSE 1 END,
			service_encounter.started_at DESC LIMIT 1`, memberNumber).Scan(
		&item.ID, &item.EncounterNumber, &item.PolicyMemberID, &item.ProviderID,
		&item.ProviderName, &item.EncounterType, &item.EncounterDate, &item.StartedAt,
		&item.CompletedAt, &item.Status, &item.Notes, &item.CreatedAt, &item.CreatedBy,
		&item.CopaymentAmount, &item.CopaymentMethod, &item.CopaymentReceiptNumber,
		&item.MemberID, &item.MemberNumber, &item.MemberName, &item.PolicyID,
		&item.PolicyCode, &item.PolicyName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEncounterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find current encounter: %w", err)
	}
	return item, nil
}

func (r *EncounterRepository) ListByMember(ctx context.Context, memberNumber string) ([]model.EncounterDetails, error) {
	rows, err := r.db.Query(ctx, `SELECT service_encounter.id, service_encounter.encounter_number,
		service_encounter.policy_member_id, service_encounter.provider_id, organisation_unit_hierrachy.org_unit_name,
		service_encounter.encounter_type, service_encounter.encounter_date,
		service_encounter.started_at, service_encounter.completed_at, service_encounter.status,
		service_encounter.notes, service_encounter.created_at, service_encounter.created_by,
		service_encounter.copayment_amount, service_encounter.copayment_method, service_encounter.copayment_receipt_number,
		member.id, member.number, CONCAT_WS(' ', member.first_name, member.last_name),
		policy.id, policy.policy_code, policy.name
		FROM service_encounter
		JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		JOIN member ON member.id = policy_member.member_id
		JOIN policy ON policy.id = policy_member.policy_id
		JOIN provider ON provider.id = service_encounter.provider_id
		JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = provider.organisation_unit_id
		WHERE member.is_current=TRUE AND service_encounter.is_current=TRUE AND member.number = $1
		ORDER BY service_encounter.encounter_date DESC, service_encounter.started_at DESC`, memberNumber)
	if err != nil {
		return nil, fmt.Errorf("list member encounters: %w", err)
	}
	defer rows.Close()
	items := make([]model.EncounterDetails, 0)
	for rows.Next() {
		var item model.EncounterDetails
		if err := rows.Scan(&item.ID, &item.EncounterNumber, &item.PolicyMemberID, &item.ProviderID,
			&item.ProviderName, &item.EncounterType, &item.EncounterDate, &item.StartedAt,
			&item.CompletedAt, &item.Status, &item.Notes, &item.CreatedAt, &item.CreatedBy,
			&item.CopaymentAmount, &item.CopaymentMethod, &item.CopaymentReceiptNumber,
			&item.MemberID, &item.MemberNumber, &item.MemberName, &item.PolicyID,
			&item.PolicyCode, &item.PolicyName); err != nil {
			return nil, fmt.Errorf("scan member encounter: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *EncounterRepository) Invoice(ctx context.Context, encounterID int64) (*model.EncounterInvoice, error) {
	item := &model.EncounterDetails{}
	err := r.db.QueryRow(ctx, `SELECT service_encounter.id, service_encounter.encounter_number,
		service_encounter.policy_member_id, service_encounter.provider_id, organisation_unit_hierrachy.org_unit_name,
		service_encounter.encounter_type, service_encounter.encounter_date,
		service_encounter.started_at, service_encounter.completed_at, service_encounter.status,
		service_encounter.notes, service_encounter.created_at, service_encounter.created_by,
		service_encounter.copayment_amount, service_encounter.copayment_method, service_encounter.copayment_receipt_number,
		member.id, member.number, CONCAT_WS(' ', member.first_name, member.last_name),
		policy.id, policy.policy_code, policy.name
		FROM service_encounter
		JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		JOIN member ON member.id = policy_member.member_id
		JOIN policy ON policy.id = policy_member.policy_id
		JOIN provider ON provider.id = service_encounter.provider_id
		JOIN organisation_unit_hierrachy ON organisation_unit_hierrachy.id = provider.organisation_unit_id
		WHERE service_encounter.is_current=TRUE AND service_encounter.id = $1`, encounterID).Scan(
		&item.ID, &item.EncounterNumber, &item.PolicyMemberID, &item.ProviderID,
		&item.ProviderName, &item.EncounterType, &item.EncounterDate, &item.StartedAt,
		&item.CompletedAt, &item.Status, &item.Notes, &item.CreatedAt, &item.CreatedBy,
		&item.CopaymentAmount, &item.CopaymentMethod, &item.CopaymentReceiptNumber,
		&item.MemberID, &item.MemberNumber, &item.MemberName, &item.PolicyID,
		&item.PolicyCode, &item.PolicyName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEncounterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find encounter invoice: %w", err)
	}
	if item.Status != "COMPLETED" {
		return nil, ErrEncounterNotCompleted
	}
	lines, err := r.ListUtilization(ctx, encounterID)
	if err != nil {
		return nil, err
	}
	return &model.EncounterInvoice{Encounter: *item, Lines: lines}, nil
}

func (r *EncounterRepository) ListUtilization(ctx context.Context, encounterID int64) ([]model.ServiceUtilization, error) {
	rows, err := r.db.Query(ctx, `SELECT service_utilization.id, service_utilization.encounter_id,
		service_utilization.service_id, service_utilization.policy_service_id,
		service.service_code, service.service_type, service.service_name,
		service_utilization.service_date, service_utilization.quantity,
		COALESCE(service_utilization.unit_amount, 0), COALESCE(service_utilization.total_amount, 0),
		COALESCE(service_utilization.coverage_percentage, 0), COALESCE(service_utilization.covered_amount, 0),
		COALESCE(service_utilization.member_amount, 0), service_utilization.authorization_number,
		service_utilization.status, service_utilization.notes, service_utilization.created_at,
		service_utilization.created_by FROM service_utilization
		JOIN service ON service.id = service_utilization.service_id
		WHERE service_utilization.is_current=TRUE AND service_utilization.encounter_id = $1 ORDER BY service_utilization.created_at, service_utilization.id`, encounterID)
	if err != nil {
		return nil, fmt.Errorf("list service utilization: %w", err)
	}
	defer rows.Close()
	items := make([]model.ServiceUtilization, 0)
	for rows.Next() {
		var item model.ServiceUtilization
		if err := rows.Scan(&item.ID, &item.EncounterID, &item.ServiceID, &item.PolicyServiceID,
			&item.ServiceCode, &item.ServiceType, &item.ServiceName, &item.ServiceDate,
			&item.Quantity, &item.UnitAmount, &item.TotalAmount, &item.CoveragePercentage,
			&item.CoveredAmount, &item.MemberAmount, &item.AuthorizationNumber, &item.Status,
			&item.Notes, &item.CreatedAt, &item.CreatedBy); err != nil {
			return nil, fmt.Errorf("scan service utilization: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *EncounterRepository) RecordUtilization(ctx context.Context, input *model.RecordUtilization) (*model.ServiceUtilization, error) {
	beginner, ok := r.db.(transactionBeginner)
	if !ok {
		return nil, errors.New("record utilization: database does not support transactions")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin utilization transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	var policyID, memberID int64
	if err := tx.QueryRow(ctx, `SELECT service_encounter.status, policy_member.policy_id, policy_member.member_id
		FROM service_encounter JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		WHERE service_encounter.is_current=TRUE AND service_encounter.id = $1 FOR UPDATE`, input.EncounterID).Scan(&status, &policyID, &memberID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEncounterNotFound
	} else if err != nil {
		return nil, fmt.Errorf("lock encounter: %w", err)
	}
	if status != "IN_PROGRESS" {
		return nil, ErrEncounterNotInProgress
	}
	var serviceID int64
	var coverage, copayment float64
	var quantityLimit *int
	var amountLimit *float64
	var authorizationRequired bool
	err = tx.QueryRow(ctx, `SELECT policy_service.service_id, policy_service.coverage_percentage,
		policy_service.copayment_amount, policy_service.quantity_limit,
		policy_service.amount_limit, policy_service.requires_authorization
		FROM policy_service
		JOIN service ON service.id = policy_service.service_id
		JOIN policy_member ON policy_member.policy_id = policy_service.policy_id
		JOIN service_encounter ON service_encounter.policy_member_id = policy_member.id
		WHERE policy_service.id = $1 AND policy_service.policy_id = $2
			AND service_encounter.id = $3 AND policy_service.is_current=TRUE AND LOWER(policy_service.status) = 'active'
			AND service.is_current=TRUE AND LOWER(service.status) = 'active'
			AND policy_member.effective_date + policy_service.waiting_period_days <= CURRENT_DATE`, input.PolicyServiceID, policyID, input.EncounterID).
		Scan(&serviceID, &coverage, &copayment, &quantityLimit, &amountLimit, &authorizationRequired)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrServiceNotCovered
	}
	if err != nil {
		return nil, fmt.Errorf("resolve covered service: %w", err)
	}
	if authorizationRequired && (input.AuthorizationNumber == nil || *input.AuthorizationNumber == "") {
		return nil, ErrAuthorizationRequired
	}
	// The provider tariff is authoritative; never charge a client-supplied price.
	if err := tx.QueryRow(ctx, `SELECT tariff.service_cost`+encounterTariff, input.EncounterID, serviceID).Scan(&input.UnitAmount); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrProviderTariffUnavailable
	} else if err != nil {
		return nil, fmt.Errorf("resolve provider tariff: %w", err)
	}
	var usedQuantity, usedAmount float64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(service_utilization.quantity), 0), COALESCE(SUM(service_utilization.covered_amount), 0)
		FROM service_utilization
		JOIN service_encounter ON service_encounter.id = service_utilization.encounter_id
		JOIN policy_member ON policy_member.id = service_encounter.policy_member_id
		WHERE service_utilization.is_current=TRUE AND service_encounter.is_current=TRUE AND service_utilization.policy_service_id = $1 AND policy_member.member_id = $2
			AND service_utilization.status <> 'CANCELLED'`, input.PolicyServiceID, memberID).
		Scan(&usedQuantity, &usedAmount); err != nil {
		return nil, fmt.Errorf("calculate service usage: %w", err)
	}
	total := roundMoney(input.Quantity * input.UnitAmount)
	covered := roundMoney(math.Max(0, total*(coverage/100)-copayment))
	memberAmount := roundMoney(total - covered)
	if (quantityLimit != nil && usedQuantity+input.Quantity > float64(*quantityLimit)) || (amountLimit != nil && usedAmount+covered > *amountLimit) {
		return nil, ErrServiceLimitExceeded
	}
	item := &model.ServiceUtilization{}
	err = tx.QueryRow(ctx, `INSERT INTO service_utilization (encounter_id, service_id,
		policy_service_id, service_date, quantity, unit_amount, total_amount,
		coverage_percentage, covered_amount, member_amount, authorization_number,
		status, notes, created_by) VALUES ($1, $2, $3, CURRENT_DATE, $4, $5, $6,
		$7, $8, $9, $10, 'RECORDED', $11, $12)
		RETURNING id, encounter_id, service_id, policy_service_id, service_date,
		quantity, unit_amount, total_amount, coverage_percentage, covered_amount,
		member_amount, authorization_number, status, notes, created_at, created_by`,
		input.EncounterID, serviceID, input.PolicyServiceID, input.Quantity, input.UnitAmount,
		total, coverage, covered, memberAmount, input.AuthorizationNumber, input.Notes, input.CreatedBy).
		Scan(&item.ID, &item.EncounterID, &item.ServiceID, &item.PolicyServiceID,
			&item.ServiceDate, &item.Quantity, &item.UnitAmount, &item.TotalAmount,
			&item.CoveragePercentage, &item.CoveredAmount, &item.MemberAmount,
			&item.AuthorizationNumber, &item.Status, &item.Notes, &item.CreatedAt, &item.CreatedBy)
	if err != nil {
		return nil, fmt.Errorf("insert service utilization: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT service_code, service_type, service_name FROM service WHERE id = $1`, serviceID).Scan(&item.ServiceCode, &item.ServiceType, &item.ServiceName); err != nil {
		return nil, fmt.Errorf("load utilized service: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit utilization transaction: %w", err)
	}
	return item, nil
}

func (r *EncounterRepository) SetStatus(ctx context.Context, encounterID int64, status, updatedBy string) (*model.EncounterDetails, error) {
	var memberNumber string
	err := r.db.QueryRow(ctx, `UPDATE service_encounter SET status = $2::varchar,
		completed_at = CASE WHEN $2::varchar = 'COMPLETED' THEN CURRENT_TIMESTAMP ELSE completed_at END,
		updated_at = CURRENT_TIMESTAMP, updated_by = $3 WHERE is_current=TRUE AND id = $1 AND status = 'IN_PROGRESS'
		RETURNING (SELECT member.number FROM policy_member JOIN member ON member.id = policy_member.member_id WHERE policy_member.id = service_encounter.policy_member_id)`, encounterID, status, updatedBy).Scan(&memberNumber)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrEncounterNotInProgress
	}
	if err != nil {
		return nil, fmt.Errorf("update encounter status: %w", err)
	}
	return r.CurrentByMember(ctx, memberNumber)
}

func roundMoney(value float64) float64 { return math.Round(value*100) / 100 }

var ErrProviderTariffUnavailable = errors.New("no current service cost is configured for the encounter provider")

const encounterTariff = ` FROM provider_service tariff
 JOIN provider ON provider.id=tariff.provider_id
 JOIN service_encounter encounter ON encounter.provider_id=provider.id
 WHERE encounter.is_current=TRUE AND tariff.is_current=TRUE AND provider.is_current=TRUE AND encounter.id=$1 AND tariff.service_id=$2
 AND provider.is_current=TRUE AND LOWER(provider.status)='active' AND LOWER(tariff.status)='active'
 AND tariff.effective_from<=CURRENT_DATE
 AND (tariff.effective_to IS NULL OR tariff.effective_to>=CURRENT_DATE)
 ORDER BY tariff.effective_from DESC,tariff.id DESC LIMIT 1 `

type EncounterServiceOption struct {
	PolicyServiceID int64   `json:"policy_service_id"`
	ServiceName     string  `json:"service_name"`
	ServiceCode     string  `json:"service_code"`
	UnitAmount      float64 `json:"unit_amount"`
}

func (r *EncounterRepository) ServiceOptions(ctx context.Context, encounterID int64) ([]EncounterServiceOption, error) {
	rows, err := r.db.Query(ctx, `SELECT ps.id,s.service_name,s.service_code,price.service_cost
 FROM service_encounter e JOIN policy_member pm ON pm.id=e.policy_member_id
 JOIN policy_service ps ON ps.policy_id=pm.policy_id
 JOIN service s ON s.id=ps.service_id
 JOIN LATERAL (SELECT tariff.service_cost FROM provider_service tariff
 JOIN provider p ON p.id=tariff.provider_id
 WHERE tariff.is_current=TRUE AND p.is_current=TRUE AND tariff.provider_id=e.provider_id AND tariff.service_id=s.id
 AND LOWER(p.status)='active' AND LOWER(tariff.status)='active'
 AND tariff.effective_from<=CURRENT_DATE AND (tariff.effective_to IS NULL OR tariff.effective_to>=CURRENT_DATE)
 ORDER BY tariff.effective_from DESC,tariff.id DESC LIMIT 1) price ON TRUE
 WHERE e.is_current=TRUE AND pm.is_current=TRUE AND ps.is_current=TRUE AND s.is_current=TRUE AND e.id=$1 AND e.status='IN_PROGRESS' AND LOWER(ps.status)='active' AND LOWER(s.status)='active'
 AND pm.effective_date+ps.waiting_period_days<=CURRENT_DATE
 ORDER BY s.service_name,ps.id`, encounterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []EncounterServiceOption{}
	for rows.Next() {
		var item EncounterServiceOption
		if err := rows.Scan(&item.PolicyServiceID, &item.ServiceName, &item.ServiceCode, &item.UnitAmount); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

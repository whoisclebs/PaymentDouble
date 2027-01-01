package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// GORM models with composite indexes scoped by (run_id, provider, ...).

type credentialRow struct {
	ID           uint      `gorm:"primaryKey"`
	RunID        string    `gorm:"size:100;uniqueIndex:idx_cred_run_prov_client,priority:1"`
	Provider     string    `gorm:"size:50;uniqueIndex:idx_cred_run_prov_client,priority:2"`
	ClientID     string    `gorm:"size:255;uniqueIndex:idx_cred_run_prov_client,priority:3"`
	ClientSecret string    `gorm:"size:255"`
	CreatedAt    time.Time
}

func (credentialRow) TableName() string { return "pd_credentials" }

type tokenRow struct {
	ID        uint      `gorm:"primaryKey"`
	RunID     string    `gorm:"size:100;uniqueIndex:idx_tok_run_prov_val,priority:1"`
	Provider  string    `gorm:"size:50;uniqueIndex:idx_tok_run_prov_val,priority:2"`
	Token     string    `gorm:"size:255;uniqueIndex:idx_tok_run_prov_val,priority:3"`
	Scope     string    `gorm:"size:255"`
	ExpiresAt time.Time `gorm:"index"`
	CreatedAt time.Time
}

func (tokenRow) TableName() string { return "pd_tokens" }

type cardTokenRow struct {
	ID         uint      `gorm:"primaryKey"`
	RunID      string    `gorm:"size:100;uniqueIndex:idx_ctok_run_prov_val,priority:1"`
	Provider   string    `gorm:"size:50;uniqueIndex:idx_ctok_run_prov_val,priority:2"`
	Token      string    `gorm:"size:255;uniqueIndex:idx_ctok_run_prov_val,priority:3"`
	CardNumber string    `gorm:"size:64"`
	CardLast4  string    `gorm:"size:8"`
	CardBrand  string    `gorm:"size:32"`
	CreatedAt  time.Time
}

func (cardTokenRow) TableName() string { return "pd_card_tokens" }

type paymentRow struct {
	ID                string    `gorm:"primaryKey;size:100"`
	RunID             string    `gorm:"size:100;uniqueIndex:idx_pay_run_prov_pid,priority:1;index:idx_pay_run_prov,priority:1;index:idx_pay_run_prov_ref,priority:1;index:idx_pay_run_prov_tid,priority:1"`
	Provider          string    `gorm:"size:50;uniqueIndex:idx_pay_run_prov_pid,priority:2;index:idx_pay_run_prov,priority:2;index:idx_pay_run_prov_ref,priority:2;index:idx_pay_run_prov_tid,priority:2"`
	PaymentID         string    `gorm:"size:100;uniqueIndex:idx_pay_run_prov_pid,priority:3"`
	Reference         string    `gorm:"size:150;index:idx_pay_run_prov_ref,priority:3"`
	ExternalTID       string    `gorm:"column:external_tid;size:150;index:idx_pay_run_prov_tid,priority:3"`
	NSU               string    `gorm:"size:100"`
	AuthCode          string    `gorm:"size:100"`
	ProofOfSale       string    `gorm:"size:100"`
	Status            string    `gorm:"size:40"`
	Amount            int
	CapturedAmount    int
	RefundedAmount    int
	Currency          string    `gorm:"size:10"`
	Installments      int
	PaymentMethodType string    `gorm:"size:40"`
	CardLast4         string    `gorm:"size:8"`
	CardBrand         string    `gorm:"size:32"`
	ReturnCode        string    `gorm:"size:32"`
	ReturnMessage     string    `gorm:"size:500"`
	Scenario          string    `gorm:"size:64"`
	ProviderMetaJSON  string    `gorm:"type:text"`
	CreatedAt         time.Time `gorm:"index"`
	UpdatedAt         time.Time
}

func (paymentRow) TableName() string { return "pd_payments" }

type chargeRow struct {
	RowID             string    `gorm:"primaryKey;size:255"`
	ID                string    `gorm:"size:100;index:idx_chg_run_prov_id,priority:3"`
	PaymentID         string    `gorm:"size:100;index:idx_chg_run_prov_pay,priority:3"`
	RunID             string    `gorm:"size:100;index:idx_chg_run_prov_id,priority:1;index:idx_chg_run_prov_pay,priority:1"`
	Provider          string    `gorm:"size:50;index:idx_chg_run_prov_id,priority:2;index:idx_chg_run_prov_pay,priority:2"`
	Reference         string    `gorm:"size:150"`
	Status            string    `gorm:"size:40"`
	Amount            int
	CapturedAmount    int
	RefundedAmount    int
	Currency          string    `gorm:"size:10"`
	Installments      int
	PaymentMethodType string    `gorm:"size:40"`
	CardLast4         string    `gorm:"size:8"`
	CardBrand         string    `gorm:"size:32"`
	ReturnCode        string    `gorm:"size:32"`
	ReturnMessage     string    `gorm:"size:500"`
	ProviderMetaJSON  string    `gorm:"type:text"`
	CreatedAt         time.Time `gorm:"index"`
	UpdatedAt         time.Time
}

func (chargeRow) TableName() string { return "pd_charges" }

type refundRow struct {
	RowID            string    `gorm:"primaryKey;size:255"`
	ID               string    `gorm:"size:100"`
	PaymentID        string    `gorm:"size:100;index:idx_ref_run_prov_pay,priority:3"`
	ChargeID         string    `gorm:"size:100"`
	RunID            string    `gorm:"size:100;index:idx_ref_run_prov_pay,priority:1"`
	Provider         string    `gorm:"size:50;index:idx_ref_run_prov_pay,priority:2"`
	Amount           int
	Status           string    `gorm:"size:40"`
	ReturnCode       string    `gorm:"size:32"`
	ReturnMessage    string    `gorm:"size:500"`
	ProviderMetaJSON string    `gorm:"type:text"`
	CreatedAt        time.Time `gorm:"index"`
}

func (refundRow) TableName() string { return "pd_refunds" }

type chaosRuleRow struct {
	ID            string    `gorm:"primaryKey;size:100"`
	RunID         string    `gorm:"size:100;index"`
	Provider      string    `gorm:"size:50"`
	Operation     string    `gorm:"size:64"`
	Reference     string    `gorm:"size:150"`
	CardNumber    string    `gorm:"size:64"`
	Amount        int
	Scenario      string    `gorm:"size:64"`
	RemainingUses int
	CreatedAt     time.Time `gorm:"index"`
}

func (chaosRuleRow) TableName() string { return "pd_chaos_rules" }

type requestLogRow struct {
	ID          string    `gorm:"primaryKey;size:100"`
	RunID       string    `gorm:"size:100;index"`
	Provider    string    `gorm:"size:50"`
	Method      string    `gorm:"size:16"`
	Path        string    `gorm:"size:500"`
	Query       string    `gorm:"size:500"`
	StatusCode  int
	DurationMs  int64
	HeadersJSON string    `gorm:"type:text"`
	Body        string    `gorm:"type:text"`
	Response    string    `gorm:"type:text"`
	CreatedAt   time.Time `gorm:"index"`
}

func (requestLogRow) TableName() string { return "pd_request_logs" }

type webhookEndpointRow struct {
	ID             string    `gorm:"primaryKey;size:100"`
	RunID          string    `gorm:"size:100;index"`
	Provider       string    `gorm:"size:50;index"`
	URL            string    `gorm:"size:1000"`
	Secret         string    `gorm:"size:255"`
	EventsJSON     string    `gorm:"type:text"`
	DelayMs        int
	DuplicateCount int
	CreatedAt      time.Time `gorm:"index"`
}

func (webhookEndpointRow) TableName() string { return "pd_webhook_endpoints" }

type webhookDeliveryRow struct {
	ID             string     `gorm:"primaryKey;size:100"`
	EventID        string     `gorm:"size:100;index"`
	EndpointID     string     `gorm:"size:100;index"`
	RunID          string     `gorm:"size:100;index"`
	Provider       string     `gorm:"size:50"`
	EventType      string     `gorm:"size:100"`
	URL            string     `gorm:"size:1000"`
	Secret         string     `gorm:"size:255"`
	Payload        string     `gorm:"type:text"`
	Status         string     `gorm:"size:32;index"`
	Attempts       int
	LastStatusCode int
	LastError      string     `gorm:"type:text"`
	ScheduledAt    time.Time  `gorm:"index"`
	DeliveredAt    *time.Time
	CreatedAt      time.Time  `gorm:"index"`
}

func (webhookDeliveryRow) TableName() string { return "pd_webhook_deliveries" }

// SQLiteStore implements Store backed by SQLite via glebarez/sqlite and GORM.
type SQLiteStore struct {
	db *gorm.DB
	mu sync.Mutex // serializes compound check-then-write operations safely
}

func NewSQLiteStore(dsn string) (*SQLiteStore, error) {
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dsn, err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("sqlite underlying db: %w", err)
	}
	// Single connection eliminates SQLITE_BUSY under concurrent goroutines.
	sqlDB.SetMaxOpenConns(1)
	if _, err := sqlDB.Exec("PRAGMA busy_timeout = 5000;"); err != nil {
		return nil, fmt.Errorf("sqlite busy_timeout: %w", err)
	}

	if err := db.AutoMigrate(
		&credentialRow{},
		&tokenRow{},
		&cardTokenRow{},
		&paymentRow{},
		&chargeRow{},
		&refundRow{},
		&chaosRuleRow{},
		&requestLogRow{},
		&webhookEndpointRow{},
		&webhookDeliveryRow{},
	); err != nil {
		return nil, fmt.Errorf("sqlite automigrate: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func paymentPK(runID, provider, paymentID string) string {
	return domain.NormalizeRunID(runID) + ":" + strings.ToLower(provider) + ":" + paymentID
}

func encodeJSON(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

func decodeMeta(s string) map[string]any {
	if s == "" {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return nil
	}
	return m
}

func (s *SQLiteStore) rowToPayment(row *paymentRow) *domain.Payment {
	return &domain.Payment{
		ID:                row.PaymentID,
		RunID:             row.RunID,
		Provider:          row.Provider,
		Reference:         row.Reference,
		ExternalTID:       row.ExternalTID,
		NSU:               row.NSU,
		AuthCode:          row.AuthCode,
		ProofOfSale:       row.ProofOfSale,
		Status:            domain.PaymentStatus(row.Status),
		Amount:            row.Amount,
		CapturedAmount:    row.CapturedAmount,
		RefundedAmount:    row.RefundedAmount,
		Currency:          row.Currency,
		Installments:      row.Installments,
		PaymentMethodType: row.PaymentMethodType,
		CardLast4:         row.CardLast4,
		CardBrand:         row.CardBrand,
		ReturnCode:        row.ReturnCode,
		ReturnMessage:     row.ReturnMessage,
		Scenario:          domain.Scenario(row.Scenario),
		ProviderMeta:      decodeMeta(row.ProviderMetaJSON),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func (s *SQLiteStore) attachRelations(p *domain.Payment) error {
	var chRows []chargeRow
	if err := s.db.Where("run_id = ? AND provider = ? AND payment_id = ?", p.RunID, p.Provider, p.ID).
		Order("created_at asc").Find(&chRows).Error; err != nil {
		return err
	}
	if len(chRows) > 0 {
		p.Charges = make([]*domain.Charge, len(chRows))
		for i := range chRows {
			p.Charges[i] = rowToCharge(&chRows[i])
		}
	}

	var rfRows []refundRow
	if err := s.db.Where("run_id = ? AND provider = ? AND payment_id = ?", p.RunID, p.Provider, p.ID).
		Order("created_at asc").Find(&rfRows).Error; err != nil {
		return err
	}
	if len(rfRows) > 0 {
		p.Refunds = make([]*domain.Refund, len(rfRows))
		for i := range rfRows {
			p.Refunds[i] = rowToRefund(&rfRows[i])
		}
	}
	return nil
}

func rowToCharge(row *chargeRow) *domain.Charge {
	return &domain.Charge{
		ID:                row.ID,
		PaymentID:         row.PaymentID,
		RunID:             row.RunID,
		Provider:          row.Provider,
		Reference:         row.Reference,
		Status:            domain.PaymentStatus(row.Status),
		Amount:            row.Amount,
		CapturedAmount:    row.CapturedAmount,
		RefundedAmount:    row.RefundedAmount,
		Currency:          row.Currency,
		Installments:      row.Installments,
		PaymentMethodType: row.PaymentMethodType,
		CardLast4:         row.CardLast4,
		CardBrand:         row.CardBrand,
		ReturnCode:        row.ReturnCode,
		ReturnMessage:     row.ReturnMessage,
		ProviderMeta:      decodeMeta(row.ProviderMetaJSON),
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
}

func rowToRefund(row *refundRow) *domain.Refund {
	return &domain.Refund{
		ID:            row.ID,
		PaymentID:     row.PaymentID,
		ChargeID:      row.ChargeID,
		RunID:         row.RunID,
		Provider:      row.Provider,
		Amount:        row.Amount,
		Status:        row.Status,
		ReturnCode:    row.ReturnCode,
		ReturnMessage: row.ReturnMessage,
		ProviderMeta:  decodeMeta(row.ProviderMetaJSON),
		CreatedAt:     row.CreatedAt,
	}
}

// Credentials

func (s *SQLiteStore) UpsertCredential(_ context.Context, cred *domain.Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(cred.RunID)
	prov := strings.ToLower(cred.Provider)
	var existing credentialRow
	err := s.db.Where("run_id = ? AND provider = ? AND client_id = ?", rid, prov, cred.ClientID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		created := cred.CreatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		return s.db.Create(&credentialRow{
			RunID:        rid,
			Provider:     prov,
			ClientID:     cred.ClientID,
			ClientSecret: cred.ClientSecret,
			CreatedAt:    created,
		}).Error
	}
	if err != nil {
		return err
	}
	existing.ClientSecret = cred.ClientSecret
	return s.db.Save(&existing).Error
}

func (s *SQLiteStore) ValidateCredential(_ context.Context, runID, provider, clientID, clientSecret string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row credentialRow
	err := s.db.Where("run_id = ? AND provider = ? AND client_id = ? AND client_secret = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), clientID, clientSecret).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// OAuth Tokens

func (s *SQLiteStore) SaveToken(_ context.Context, tok *domain.Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := tok.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&tokenRow{
		RunID:     domain.NormalizeRunID(tok.RunID),
		Provider:  strings.ToLower(tok.Provider),
		Token:     tok.Token,
		Scope:     tok.Scope,
		ExpiresAt: tok.ExpiresAt,
		CreatedAt: created,
	}).Error
}

func (s *SQLiteStore) ValidateToken(_ context.Context, runID, provider, token string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row tokenRow
	err := s.db.Where("run_id = ? AND provider = ? AND token = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), token).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return time.Now().Before(row.ExpiresAt), nil
}

// Card Tokens

func (s *SQLiteStore) SaveCardToken(_ context.Context, ct *domain.CardToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := ct.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&cardTokenRow{
		RunID:      domain.NormalizeRunID(ct.RunID),
		Provider:   strings.ToLower(ct.Provider),
		Token:      ct.Token,
		CardNumber: ct.CardNumber,
		CardLast4:  ct.CardLast4,
		CardBrand:  ct.CardBrand,
		CreatedAt:  created,
	}).Error
}

func (s *SQLiteStore) GetCardToken(_ context.Context, runID, provider, token string) (*domain.CardToken, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row cardTokenRow
	err := s.db.Where("run_id = ? AND provider = ? AND token = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), token).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &domain.CardToken{
		RunID:      row.RunID,
		Provider:   row.Provider,
		Token:      row.Token,
		CardNumber: row.CardNumber,
		CardLast4:  row.CardLast4,
		CardBrand:  row.CardBrand,
		CreatedAt:  row.CreatedAt,
	}, true, nil
}

// Payments

func (s *SQLiteStore) CreatePayment(_ context.Context, p *domain.Payment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(p.RunID)
	prov := strings.ToLower(p.Provider)
	now := time.Now().UTC()
	created := p.CreatedAt
	if created.IsZero() {
		created = now
	}
	updated := p.UpdatedAt
	if updated.IsZero() {
		updated = created
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if p.Reference != "" {
			var count int64
			if err := tx.Model(&paymentRow{}).
				Where("run_id = ? AND provider = ? AND reference = ?", rid, prov, p.Reference).
				Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return domain.DuplicateReference("reference already exists")
			}
		}

		pk := paymentPK(rid, prov, p.ID)
		row := &paymentRow{
			ID:                pk,
			RunID:             rid,
			Provider:          prov,
			PaymentID:         p.ID,
			Reference:         p.Reference,
			ExternalTID:       p.ExternalTID,
			NSU:               p.NSU,
			AuthCode:          p.AuthCode,
			ProofOfSale:       p.ProofOfSale,
			Status:            string(p.Status),
			Amount:            p.Amount,
			CapturedAmount:    p.CapturedAmount,
			RefundedAmount:    p.RefundedAmount,
			Currency:          p.Currency,
			Installments:      p.Installments,
			PaymentMethodType: p.PaymentMethodType,
			CardLast4:         p.CardLast4,
			CardBrand:         p.CardBrand,
			ReturnCode:        p.ReturnCode,
			ReturnMessage:     p.ReturnMessage,
			Scenario:          string(p.Scenario),
			ProviderMetaJSON:  encodeJSON(p.ProviderMeta),
			CreatedAt:         created,
			UpdatedAt:         updated,
		}
		if err := tx.Create(row).Error; err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "unique") {
				return domain.DuplicateReference("payment id already exists")
			}
			return err
		}

		for _, ch := range p.Charges {
			chCreated := ch.CreatedAt
			if chCreated.IsZero() {
				chCreated = created
			}
			chUpdated := ch.UpdatedAt
			if chUpdated.IsZero() {
				chUpdated = chCreated
			}
			cr := &chargeRow{
				RowID:             paymentPK(rid, prov, ch.ID),
				ID:                ch.ID,
				PaymentID:         p.ID,
				RunID:             rid,
				Provider:          prov,
				Reference:         ch.Reference,
				Status:            string(ch.Status),
				Amount:            ch.Amount,
				CapturedAmount:    ch.CapturedAmount,
				RefundedAmount:    ch.RefundedAmount,
				Currency:          ch.Currency,
				Installments:      ch.Installments,
				PaymentMethodType: ch.PaymentMethodType,
				CardLast4:         ch.CardLast4,
				CardBrand:         ch.CardBrand,
				ReturnCode:        ch.ReturnCode,
				ReturnMessage:     ch.ReturnMessage,
				ProviderMetaJSON:  encodeJSON(ch.ProviderMeta),
				CreatedAt:         chCreated,
				UpdatedAt:         chUpdated,
			}
			if err := tx.Create(cr).Error; err != nil {
				return err
			}
		}

		for _, rf := range p.Refunds {
			rfCreated := rf.CreatedAt
			if rfCreated.IsZero() {
				rfCreated = created
			}
			rr := &refundRow{
				RowID:            paymentPK(rid, prov, rf.ID),
				ID:               rf.ID,
				PaymentID:        p.ID,
				ChargeID:         rf.ChargeID,
				RunID:            rid,
				Provider:         prov,
				Amount:           rf.Amount,
				Status:           rf.Status,
				ReturnCode:       rf.ReturnCode,
				ReturnMessage:    rf.ReturnMessage,
				ProviderMetaJSON: encodeJSON(rf.ProviderMeta),
				CreatedAt:        rfCreated,
			}
			if err := tx.Create(rr).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLiteStore) GetPaymentByID(_ context.Context, runID, provider, id string) (*domain.Payment, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(provider)
	var row paymentRow
	err := s.db.Where("run_id = ? AND provider = ? AND (payment_id = ? OR external_tid = ?)", rid, prov, id, id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	p := s.rowToPayment(&row)
	if err := s.attachRelations(p); err != nil {
		return nil, false, err
	}
	return p, true, nil
}

func (s *SQLiteStore) GetPaymentByReference(_ context.Context, runID, provider, reference string) (*domain.Payment, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(provider)
	var row paymentRow
	err := s.db.Where("run_id = ? AND provider = ? AND reference = ?", rid, prov, reference).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	p := s.rowToPayment(&row)
	if err := s.attachRelations(p); err != nil {
		return nil, false, err
	}
	return p, true, nil
}

func (s *SQLiteStore) UpdatePayment(_ context.Context, p *domain.Payment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(p.RunID)
	prov := strings.ToLower(p.Provider)
	pk := paymentPK(rid, prov, p.ID)
	var row paymentRow
	if err := s.db.Where("id = ?", pk).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.NotFound("payment not found")
		}
		return err
	}
	row.ExternalTID = p.ExternalTID
	row.NSU = p.NSU
	row.AuthCode = p.AuthCode
	row.ProofOfSale = p.ProofOfSale
	row.Status = string(p.Status)
	row.Amount = p.Amount
	row.CapturedAmount = p.CapturedAmount
	row.RefundedAmount = p.RefundedAmount
	row.Currency = p.Currency
	row.Installments = p.Installments
	row.PaymentMethodType = p.PaymentMethodType
	row.CardLast4 = p.CardLast4
	row.CardBrand = p.CardBrand
	row.ReturnCode = p.ReturnCode
	row.ReturnMessage = p.ReturnMessage
	row.Scenario = string(p.Scenario)
	row.ProviderMetaJSON = encodeJSON(p.ProviderMeta)
	row.UpdatedAt = time.Now().UTC()
	return s.db.Save(&row).Error
}

func (s *SQLiteStore) ListPayments(_ context.Context, runID, provider string) ([]*domain.Payment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(runID)
	q := s.db.Where("run_id = ?", rid)
	if filter := strings.ToLower(strings.TrimSpace(provider)); filter != "" {
		q = q.Where("provider = ?", filter)
	}
	var rows []paymentRow
	if err := q.Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.Payment, len(rows))
	for i := range rows {
		p := s.rowToPayment(&rows[i])
		if err := s.attachRelations(p); err != nil {
			return nil, err
		}
		out[i] = p
	}
	return out, nil
}

// Charges

func (s *SQLiteStore) CreateCharge(_ context.Context, ch *domain.Charge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(ch.RunID)
	prov := strings.ToLower(ch.Provider)
	created := ch.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	updated := ch.UpdatedAt
	if updated.IsZero() {
		updated = created
	}
	err := s.db.Create(&chargeRow{
		RowID:             paymentPK(rid, prov, ch.ID),
		ID:                ch.ID,
		PaymentID:         ch.PaymentID,
		RunID:             rid,
		Provider:          prov,
		Reference:         ch.Reference,
		Status:            string(ch.Status),
		Amount:            ch.Amount,
		CapturedAmount:    ch.CapturedAmount,
		RefundedAmount:    ch.RefundedAmount,
		Currency:          ch.Currency,
		Installments:      ch.Installments,
		PaymentMethodType: ch.PaymentMethodType,
		CardLast4:         ch.CardLast4,
		CardBrand:         ch.CardBrand,
		ReturnCode:        ch.ReturnCode,
		ReturnMessage:     ch.ReturnMessage,
		ProviderMetaJSON:  encodeJSON(ch.ProviderMeta),
		CreatedAt:         created,
		UpdatedAt:         updated,
	}).Error
	if err != nil && strings.Contains(strings.ToLower(err.Error()), "unique") {
		return domain.DuplicateReference("charge id already exists")
	}
	return err
}

func (s *SQLiteStore) GetChargeByID(_ context.Context, runID, provider, id string) (*domain.Charge, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row chargeRow
	err := s.db.Where("run_id = ? AND provider = ? AND id = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), id).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return rowToCharge(&row), true, nil
}

func (s *SQLiteStore) ListChargesByPayment(_ context.Context, runID, provider, paymentID string) ([]*domain.Charge, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []chargeRow
	if err := s.db.Where("run_id = ? AND provider = ? AND payment_id = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), paymentID).
		Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.Charge, len(rows))
	for i := range rows {
		out[i] = rowToCharge(&rows[i])
	}
	return out, nil
}

func (s *SQLiteStore) UpdateCharge(_ context.Context, ch *domain.Charge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rowID := paymentPK(ch.RunID, ch.Provider, ch.ID)
	var row chargeRow
	if err := s.db.Where("row_id = ?", rowID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.NotFound("charge not found")
		}
		return err
	}
	row.Status = string(ch.Status)
	row.CapturedAmount = ch.CapturedAmount
	row.RefundedAmount = ch.RefundedAmount
	row.ReturnCode = ch.ReturnCode
	row.ReturnMessage = ch.ReturnMessage
	row.ProviderMetaJSON = encodeJSON(ch.ProviderMeta)
	row.UpdatedAt = time.Now().UTC()
	return s.db.Save(&row).Error
}

// Refunds

func (s *SQLiteStore) CreateRefund(_ context.Context, r *domain.Refund) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(r.RunID)
	prov := strings.ToLower(r.Provider)
	created := r.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&refundRow{
		RowID:            paymentPK(rid, prov, r.ID),
		ID:               r.ID,
		PaymentID:        r.PaymentID,
		ChargeID:         r.ChargeID,
		RunID:            rid,
		Provider:         prov,
		Amount:           r.Amount,
		Status:           r.Status,
		ReturnCode:       r.ReturnCode,
		ReturnMessage:    r.ReturnMessage,
		ProviderMetaJSON: encodeJSON(r.ProviderMeta),
		CreatedAt:        created,
	}).Error
}

func (s *SQLiteStore) ListRefundsByPayment(_ context.Context, runID, provider, paymentID string) ([]*domain.Refund, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []refundRow
	if err := s.db.Where("run_id = ? AND provider = ? AND payment_id = ?",
		domain.NormalizeRunID(runID), strings.ToLower(provider), paymentID).
		Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.Refund, len(rows))
	for i := range rows {
		out[i] = rowToRefund(&rows[i])
	}
	return out, nil
}

// Chaos Rules

func (s *SQLiteStore) AddRule(_ context.Context, r *chaos.Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := r.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&chaosRuleRow{
		ID:            r.ID,
		RunID:         domain.NormalizeRunID(r.RunID),
		Provider:      r.Provider,
		Operation:     r.Operation,
		Reference:     r.Reference,
		CardNumber:    r.CardNumber,
		Amount:        r.Amount,
		Scenario:      string(r.Scenario),
		RemainingUses: r.RemainingUses,
		CreatedAt:     created,
	}).Error
}

func (s *SQLiteStore) ListRules(_ context.Context, runID string) ([]*chaos.Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []chaosRuleRow
	if err := s.db.Where("run_id = ?", domain.NormalizeRunID(runID)).Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*chaos.Rule, len(rows))
	for i := range rows {
		out[i] = &chaos.Rule{
			ID:            rows[i].ID,
			RunID:         rows[i].RunID,
			Provider:      rows[i].Provider,
			Operation:     rows[i].Operation,
			Reference:     rows[i].Reference,
			CardNumber:    rows[i].CardNumber,
			Amount:        rows[i].Amount,
			Scenario:      domain.Scenario(rows[i].Scenario),
			RemainingUses: rows[i].RemainingUses,
			CreatedAt:     rows[i].CreatedAt,
		}
	}
	return out, nil
}

func (s *SQLiteStore) MatchAndConsumeRule(_ context.Context, in chaos.EvalInput) (*chaos.Rule, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []chaosRuleRow
	if err := s.db.Where("run_id = ?", domain.NormalizeRunID(in.RunID)).Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, false, err
	}
	for i := range rows {
		r := &chaos.Rule{
			ID:            rows[i].ID,
			RunID:         rows[i].RunID,
			Provider:      rows[i].Provider,
			Operation:     rows[i].Operation,
			Reference:     rows[i].Reference,
			CardNumber:    rows[i].CardNumber,
			Amount:        rows[i].Amount,
			Scenario:      domain.Scenario(rows[i].Scenario),
			RemainingUses: rows[i].RemainingUses,
			CreatedAt:     rows[i].CreatedAt,
		}
		if chaos.RuleMatches(r, in) {
			if rows[i].RemainingUses > 0 {
				rows[i].RemainingUses--
				if rows[i].RemainingUses == 0 {
					if err := s.db.Delete(&chaosRuleRow{}, "id = ?", rows[i].ID).Error; err != nil {
						return nil, false, err
					}
				} else {
					if err := s.db.Save(&rows[i]).Error; err != nil {
						return nil, false, err
					}
				}
			}
			return r, true, nil
		}
	}
	return nil, false, nil
}

func (s *SQLiteStore) ClearRules(_ context.Context, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Where("run_id = ?", domain.NormalizeRunID(runID)).Delete(&chaosRuleRow{}).Error
}

// Request Logs

func (s *SQLiteStore) AppendRequestLog(_ context.Context, entry *domain.RequestLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := entry.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&requestLogRow{
		ID:          entry.ID,
		RunID:       domain.NormalizeRunID(entry.RunID),
		Provider:    entry.Provider,
		Method:      entry.Method,
		Path:        entry.Path,
		Query:       entry.Query,
		StatusCode:  entry.StatusCode,
		DurationMs:  entry.DurationMs,
		HeadersJSON: encodeJSON(entry.Headers),
		Body:        entry.Body,
		Response:    entry.Response,
		CreatedAt:   created,
	}).Error
}

func (s *SQLiteStore) ListRequestLogs(_ context.Context, runID string, limit int) ([]*domain.RequestLog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []requestLogRow
	q := s.db.Where("run_id = ?", domain.NormalizeRunID(runID)).Order("created_at desc")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	// Reverse to chronological ascending order.
	out := make([]*domain.RequestLog, len(rows))
	for i := range rows {
		var hdrs map[string]string
		if rows[i].HeadersJSON != "" {
			_ = json.Unmarshal([]byte(rows[i].HeadersJSON), &hdrs)
		}
		out[len(rows)-1-i] = &domain.RequestLog{
			ID:         rows[i].ID,
			RunID:      rows[i].RunID,
			Provider:   rows[i].Provider,
			Method:     rows[i].Method,
			Path:       rows[i].Path,
			Query:      rows[i].Query,
			StatusCode: rows[i].StatusCode,
			DurationMs: rows[i].DurationMs,
			Headers:    hdrs,
			Body:       rows[i].Body,
			Response:   rows[i].Response,
			CreatedAt:  rows[i].CreatedAt,
		}
	}
	return out, nil
}

// Webhooks

func (s *SQLiteStore) CreateWebhookEndpoint(_ context.Context, ep *domain.WebhookEndpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := ep.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	return s.db.Create(&webhookEndpointRow{
		ID:             ep.ID,
		RunID:          domain.NormalizeRunID(ep.RunID),
		Provider:       strings.ToLower(ep.Provider),
		URL:            ep.URL,
		Secret:         ep.Secret,
		EventsJSON:     encodeJSON(ep.Events),
		DelayMs:        ep.DelayMs,
		DuplicateCount: ep.DuplicateCount,
		CreatedAt:      created,
	}).Error
}

func (s *SQLiteStore) ListWebhookEndpoints(_ context.Context, runID, provider string) ([]*domain.WebhookEndpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.db.Where("run_id = ?", domain.NormalizeRunID(runID))
	if filter := strings.ToLower(strings.TrimSpace(provider)); filter != "" {
		q = q.Where("provider = ? OR provider = '' OR provider = '*'", filter)
	}
	var rows []webhookEndpointRow
	if err := q.Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.WebhookEndpoint, len(rows))
	for i := range rows {
		var events []string
		if rows[i].EventsJSON != "" {
			_ = json.Unmarshal([]byte(rows[i].EventsJSON), &events)
		}
		out[i] = &domain.WebhookEndpoint{
			ID:             rows[i].ID,
			RunID:          rows[i].RunID,
			Provider:       rows[i].Provider,
			URL:            rows[i].URL,
			Secret:         rows[i].Secret,
			Events:         events,
			DelayMs:        rows[i].DelayMs,
			DuplicateCount: rows[i].DuplicateCount,
			CreatedAt:      rows[i].CreatedAt,
		}
	}
	return out, nil
}

func rowToDelivery(r *webhookDeliveryRow) *domain.WebhookDelivery {
	var deliveredAt *time.Time
	if r.DeliveredAt != nil {
		t := *r.DeliveredAt
		deliveredAt = &t
	}
	return &domain.WebhookDelivery{
		ID:             r.ID,
		EventID:        r.EventID,
		EndpointID:     r.EndpointID,
		RunID:          r.RunID,
		Provider:       r.Provider,
		EventType:      r.EventType,
		URL:            r.URL,
		Secret:         r.Secret,
		Payload:        r.Payload,
		Status:         r.Status,
		Attempts:       r.Attempts,
		LastStatusCode: r.LastStatusCode,
		LastError:      r.LastError,
		ScheduledAt:    r.ScheduledAt,
		DeliveredAt:    deliveredAt,
		CreatedAt:      r.CreatedAt,
	}
}

func (s *SQLiteStore) CreateWebhookDelivery(_ context.Context, d *domain.WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	created := d.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	scheduled := d.ScheduledAt
	if scheduled.IsZero() {
		scheduled = created
	}
	return s.db.Create(&webhookDeliveryRow{
		ID:             d.ID,
		EventID:        d.EventID,
		EndpointID:     d.EndpointID,
		RunID:          domain.NormalizeRunID(d.RunID),
		Provider:       strings.ToLower(d.Provider),
		EventType:      d.EventType,
		URL:            d.URL,
		Secret:         d.Secret,
		Payload:        d.Payload,
		Status:         d.Status,
		Attempts:       d.Attempts,
		LastStatusCode: d.LastStatusCode,
		LastError:      d.LastError,
		ScheduledAt:    scheduled,
		DeliveredAt:    d.DeliveredAt,
		CreatedAt:      created,
	}).Error
}

func (s *SQLiteStore) GetWebhookDelivery(_ context.Context, runID, deliveryID string) (*domain.WebhookDelivery, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row webhookDeliveryRow
	err := s.db.Where("run_id = ? AND id = ?", domain.NormalizeRunID(runID), deliveryID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return rowToDelivery(&row), true, nil
}

func (s *SQLiteStore) ListWebhookDeliveries(_ context.Context, runID string) ([]*domain.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []webhookDeliveryRow
	if err := s.db.Where("run_id = ?", domain.NormalizeRunID(runID)).Order("created_at asc").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.WebhookDelivery, len(rows))
	for i := range rows {
		out[i] = rowToDelivery(&rows[i])
	}
	return out, nil
}

func (s *SQLiteStore) ListDueWebhookDeliveries(_ context.Context, now time.Time, limit int) ([]*domain.WebhookDelivery, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows []webhookDeliveryRow
	q := s.db.Where("status = ? AND scheduled_at <= ?", "pending", now).Order("scheduled_at asc")
	if limit > 0 {
		q = q.Limit(limit)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]*domain.WebhookDelivery, len(rows))
	for i := range rows {
		out[i] = rowToDelivery(&rows[i])
	}
	return out, nil
}

func (s *SQLiteStore) UpdateWebhookDelivery(_ context.Context, d *domain.WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var row webhookDeliveryRow
	if err := s.db.Where("run_id = ? AND id = ?", domain.NormalizeRunID(d.RunID), d.ID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.NotFound("webhook delivery not found")
		}
		return err
	}
	row.Status = d.Status
	row.Attempts = d.Attempts
	row.LastStatusCode = d.LastStatusCode
	row.LastError = d.LastError
	row.ScheduledAt = d.ScheduledAt
	row.DeliveredAt = d.DeliveredAt
	return s.db.Save(&row).Error
}

// Run Lifecycle

func (s *SQLiteStore) ResetRun(_ context.Context, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rid := domain.NormalizeRunID(runID)
	return s.db.Transaction(func(tx *gorm.DB) error {
		tables := []any{
			&credentialRow{},
			&tokenRow{},
			&cardTokenRow{},
			&paymentRow{},
			&chargeRow{},
			&refundRow{},
			&chaosRuleRow{},
			&requestLogRow{},
			&webhookEndpointRow{},
			&webhookDeliveryRow{},
		}
		for _, m := range tables {
			if err := tx.Where("run_id = ?", rid).Delete(m).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLiteStore) Close() error {
	sqlDB, err := s.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

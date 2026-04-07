package storage

import (
	"log"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type CredentialRecord struct {
	gorm.Model
	Gateway      string `gorm:"index;size:50"`
	ClientId     string `gorm:"index;size:255"`
	ClientSecret string `gorm:"size:255"`
}

type TokenRecord struct {
	gorm.Model
	Gateway   string    `gorm:"index;size:50"`
	TokenStr  string    `gorm:"uniqueIndex;size:255"`
	ExpiresAt time.Time `gorm:"index"`
}

type TransactionRecord struct {
	gorm.Model
	Gateway   string `gorm:"index;size:50"`
	Tid       string `gorm:"uniqueIndex;size:100"`
	Reference string `gorm:"index;size:100"`
	Status    string `gorm:"size:50"`
	Payload   string `gorm:"type:text"`
}

type RefundRecord struct {
	gorm.Model
	Gateway  string `gorm:"index;size:50"`
	Tid      string `gorm:"index;size:100"`
	RefundId string `gorm:"uniqueIndex;size:100"`
	Amount   int
	Payload  string `gorm:"type:text"`
}

type DBStorage struct {
	db *gorm.DB
}

func NewDBStorage(dsn string) *DBStorage {
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("failed to open sqlite db %s: %v", dsn, err)
	}

	err = db.AutoMigrate(
		&CredentialRecord{},
		&TokenRecord{},
		&TransactionRecord{},
		&RefundRecord{},
	)
	if err != nil {
		log.Fatalf("failed to run autmigrations: %v", err)
	}

	return &DBStorage{db: db}
}

func (s *DBStorage) AddCredential(gateway, clientId, clientSecret string) {
	record := CredentialRecord{
		Gateway:      gateway,
		ClientId:     clientId,
		ClientSecret: clientSecret,
	}
	s.db.Where(CredentialRecord{Gateway: gateway, ClientId: clientId}).FirstOrCreate(&record)
}

func (s *DBStorage) ValidateCredential(gateway, clientId, clientSecret string) bool {
	var record CredentialRecord
	r := s.db.Where(&CredentialRecord{Gateway: gateway, ClientId: clientId, ClientSecret: clientSecret}).First(&record)
	return r.Error == nil
}

func (s *DBStorage) SaveToken(gateway, token string, expiresIn int) {
	s.db.Create(&TokenRecord{
		Gateway:   gateway,
		TokenStr:  token,
		ExpiresAt: time.Now().Add(time.Duration(expiresIn) * time.Second),
	})
}

func (s *DBStorage) IsTokenValid(gateway, token string) bool {
	var record TokenRecord
	r := s.db.Where("gateway = ? AND token_str = ?", gateway, token).First(&record)
	if r.Error != nil {
		return false
	}
	return time.Now().Before(record.ExpiresAt)
}

func (s *DBStorage) SaveTransaction(gateway, tid, ref, status, payloadJSON string) error {
	record := TransactionRecord{
		Gateway:   gateway,
		Tid:       tid,
		Reference: ref,
		Status:    status,
		Payload:   payloadJSON,
	}
	res := s.db.Create(&record)
	return res.Error
}

func (s *DBStorage) GetTransactionByTid(gateway, tid string) (*TransactionRecord, bool) {
	var record TransactionRecord
	r := s.db.Where("gateway = ? AND tid = ?", gateway, tid).First(&record)
	if r.Error != nil {
		return nil, false
	}
	return &record, true
}

func (s *DBStorage) GetTransactionByReference(gateway, ref string) (*TransactionRecord, bool) {
	var record TransactionRecord
	r := s.db.Where("gateway = ? AND reference = ?", gateway, ref).First(&record)
	if r.Error != nil {
		return nil, false
	}
	return &record, true
}

func (s *DBStorage) UpdateTransactionStatus(gateway, tid, status, payloadJSON string) error {
	var record TransactionRecord
	r := s.db.Where("gateway = ? AND tid = ?", gateway, tid).First(&record)
	if r.Error != nil {
		return r.Error
	}
	record.Status = status
	record.Payload = payloadJSON
	return s.db.Save(&record).Error
}

func (s *DBStorage) SaveRefund(gateway, tid, refundId string, amount int, payloadJSON string) error {
	record := RefundRecord{
		Gateway:  gateway,
		Tid:      tid,
		RefundId: refundId,
		Amount:   amount,
		Payload:  payloadJSON,
	}
	return s.db.Create(&record).Error
}

func (s *DBStorage) GetRefunds(gateway, tid string) []RefundRecord {
	var records []RefundRecord
	s.db.Where("gateway = ? AND tid = ?", gateway, tid).Find(&records)
	return records
}

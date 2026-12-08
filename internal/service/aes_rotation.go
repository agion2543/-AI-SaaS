package service

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-web-gin-health/internal/model"
	"go-web-gin-health/internal/utils"
)

// AESRotationPlan counts ciphertexts that would be re-encrypted. It never
// carries plaintext, ciphertext, or key material.
type AESRotationPlan struct {
	SystemConfigs        int64 `json:"system_configs"`
	PaymentChannelFields int64 `json:"payment_channel_fields"`
}

func (p AESRotationPlan) Total() int64 { return p.SystemConfigs + p.PaymentChannelFields }

type AESRotationService struct{ db *gorm.DB }

func NewAESRotationService(db *gorm.DB) *AESRotationService {
	return &AESRotationService{db: db}
}

func validateAESRotationKeys(oldSecret, newSecret string) error {
	if len(oldSecret) != 32 || len(newSecret) != 32 {
		return errors.New("AES 密钥必须恰好为 32 字节")
	}
	if oldSecret == newSecret {
		return errors.New("新旧 AES 密钥相同，无需轮换")
	}
	return nil
}

type aesCiphertextRef struct {
	apply func(tx *gorm.DB, rotated string) error
	value string
}

func collectAESCiphertexts(db *gorm.DB, lock bool) ([]aesCiphertextRef, AESRotationPlan, error) {
	var refs []aesCiphertextRef
	var plan AESRotationPlan
	if db.Migrator().HasTable(&model.SystemConfig{}) {
		query := db.Model(&model.SystemConfig{}).Where("is_encrypted = ? AND config_value <> ''", true).Order("id asc")
		if lock {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var rows []model.SystemConfig
		if err := query.Find(&rows).Error; err != nil {
			return nil, plan, err
		}
		for _, row := range rows {
			row := row
			plan.SystemConfigs++
			refs = append(refs, aesCiphertextRef{value: row.ConfigValue, apply: func(tx *gorm.DB, rotated string) error {
				res := tx.Model(&model.SystemConfig{}).Where("id = ? AND config_value = ?", row.ID, row.ConfigValue).Update("config_value", rotated)
				if res.Error != nil {
					return res.Error
				}
				if res.RowsAffected != 1 {
					return errors.New("系统配置密文已变化，轮换中止")
				}
				return nil
			}})
		}
	}
	if db.Migrator().HasTable(&model.MerchantPaymentChannel{}) {
		query := db.Model(&model.MerchantPaymentChannel{}).Order("id asc")
		if lock {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var rows []model.MerchantPaymentChannel
		if err := query.Find(&rows).Error; err != nil {
			return nil, plan, err
		}
		for _, row := range rows {
			row := row
			fields := []struct {
				column string
				value  string
			}{
				{"api_key_encrypted", row.APIKeyEncrypted},
				{"private_key_encrypted", row.PrivateKeyEncrypted},
				{"platform_key_encrypted", row.PlatformKeyEncrypted},
			}
			for _, field := range fields {
				if strings.TrimSpace(field.value) == "" {
					continue
				}
				field := field
				plan.PaymentChannelFields++
				refs = append(refs, aesCiphertextRef{value: field.value, apply: func(tx *gorm.DB, rotated string) error {
					res := tx.Model(&model.MerchantPaymentChannel{}).
						Where("id = ? AND "+field.column+" = ?", row.ID, field.value).
						Update(field.column, rotated)
					if res.Error != nil {
						return res.Error
					}
					if res.RowsAffected != 1 {
						return errors.New("支付渠道密文已变化，轮换中止")
					}
					return nil
				}})
			}
		}
	}
	return refs, plan, nil
}

// DryRun verifies every stored ciphertext decrypts under the old key and
// reports counts only. It writes nothing.
func (s *AESRotationService) DryRun(oldSecret, newSecret string) (AESRotationPlan, error) {
	if s == nil || s.db == nil {
		return AESRotationPlan{}, errors.New("AES 轮换数据库不可用")
	}
	if err := validateAESRotationKeys(oldSecret, newSecret); err != nil {
		return AESRotationPlan{}, err
	}
	refs, plan, err := collectAESCiphertexts(s.db, false)
	if err != nil {
		return AESRotationPlan{}, err
	}
	for _, ref := range refs {
		if _, err := utils.DecryptString(oldSecret, ref.value); err != nil {
			return AESRotationPlan{}, errors.New("存在无法用当前 AES 密钥解密的密文，轮换中止")
		}
	}
	return plan, nil
}

// Execute re-encrypts every ciphertext in one transaction after the caller
// supplies the dry-run counts. Any mismatch or undecryptable value aborts
// the whole rotation; the audit record commits with the updates.
func (s *AESRotationService) Execute(oldSecret, newSecret string, expected AESRotationPlan) (AESRotationPlan, error) {
	if s == nil || s.db == nil {
		return AESRotationPlan{}, errors.New("AES 轮换数据库不可用")
	}
	if err := validateAESRotationKeys(oldSecret, newSecret); err != nil {
		return AESRotationPlan{}, err
	}
	var plan AESRotationPlan
	err := s.db.Transaction(func(tx *gorm.DB) error {
		refs, current, err := collectAESCiphertexts(tx, true)
		if err != nil {
			return err
		}
		if current != expected {
			return fmt.Errorf("待轮换数量已变化（预览 %d，当前 %d），请重新预览", expected.Total(), current.Total())
		}
		plan = current
		for _, ref := range refs {
			rotated, err := utils.ReEncryptString(oldSecret, newSecret, ref.value)
			if err != nil {
				return errors.New("存在无法用当前 AES 密钥解密的密文，轮换中止")
			}
			if err := ref.apply(tx, rotated); err != nil {
				return err
			}
		}
		return AppendAuditTx(tx, AuditEvent{
			Actor: AuditActor{Type: "local_ops"},
			Input: AuditRecordInput{
				Action:     "aes_key_rotation_executed",
				TargetType: "aes_secret",
				Detail: map[string]interface{}{
					"system_configs":         plan.SystemConfigs,
					"payment_channel_fields": plan.PaymentChannelFields,
				},
			},
		})
	})
	if err != nil {
		return AESRotationPlan{}, err
	}
	return plan, nil
}

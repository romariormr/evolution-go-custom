package chatwoot_repository

import (
	"time"

	chatwoot_model "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ChatwootMessageMapRepository interface {
	Save(m *chatwoot_model.ChatwootMessageMap) error
	// Advance sobe o status das mensagens para rank e devolve só as que mudaram
	// (nunca regride e não devolve recibo repetido).
	Advance(instanceId string, waMessageIds []string, rank int) ([]chatwoot_model.ChatwootMessageMap, error)
	DeleteOlderThan(t time.Time) error
}

type chatwootMessageMapRepository struct {
	db *gorm.DB
}

func NewChatwootMessageMapRepository(db *gorm.DB) ChatwootMessageMapRepository {
	return &chatwootMessageMapRepository{db: db}
}

func (r *chatwootMessageMapRepository) Save(m *chatwoot_model.ChatwootMessageMap) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(m).Error
}

func (r *chatwootMessageMapRepository) Advance(instanceId string, waMessageIds []string, rank int) ([]chatwoot_model.ChatwootMessageMap, error) {
	var changed []chatwoot_model.ChatwootMessageMap
	err := r.db.Model(&changed).Clauses(clause.Returning{}).
		Where("instance_id = ? AND wa_message_id IN ? AND status_rank < ?", instanceId, waMessageIds, rank).
		Update("status_rank", rank).Error
	return changed, err
}

func (r *chatwootMessageMapRepository) DeleteOlderThan(t time.Time) error {
	return r.db.Where("created_at < ?", t).Delete(&chatwoot_model.ChatwootMessageMap{}).Error
}

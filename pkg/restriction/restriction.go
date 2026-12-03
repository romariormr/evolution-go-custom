// Package restriction guarda o último aviso de restrição de conta recebido do
// WhatsApp (evento "reachout timelock": a conta fica impedida de abrir
// conversas novas por um tempo — o "shadow-ban" de quem dispara demais).
//
// O WhatsApp só AVISA (push); não há consulta sob demanda. Por isso o estado
// é gravado no banco: sobrevive a reinício e responde GET /instance/restriction.
package restriction

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
)

type Restriction struct {
	InstanceId      string     `json:"instanceId" gorm:"primaryKey"`
	Active          bool       `json:"active"`
	EnforcementType string     `json:"enforcementType,omitempty"`
	EndsAt          *time.Time `json:"endsAt,omitempty"`
	UpdatedAt       time.Time  `json:"updatedAt,omitzero"`
}

func (Restriction) TableName() string { return "instance_restrictions" }

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, now: time.Now} }

// OnEvent grava o aviso (hook registrado no whatsmeow).
func (s *Service) OnEvent(instanceId string, active bool, enforcementType string, endsAt time.Time) {
	r := Restriction{InstanceId: instanceId, Active: active, EnforcementType: enforcementType, UpdatedAt: s.now()}
	if !endsAt.IsZero() {
		e := endsAt.UTC()
		r.EndsAt = &e
	}
	s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&r)
}

// Get devolve o estado atual. Sem aviso gravado = sem restrição conhecida.
// Restrição com data de fim já passada é devolvida como inativa (o WhatsApp
// nem sempre manda o aviso de fim).
func (s *Service) Get(instanceId string) (*Restriction, error) {
	var r Restriction
	err := s.db.Where("instance_id = ?", instanceId).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &Restriction{InstanceId: instanceId}, nil
	}
	if err != nil {
		return nil, err
	}
	r.Active = r.activeAt(s.now())
	return &r, nil
}

func (r *Restriction) activeAt(now time.Time) bool {
	return r.Active && (r.EndsAt == nil || r.EndsAt.After(now))
}

// Handler GET /instance/restriction/:instanceId (apikey da instância).
// @Summary Restrição da conta (limite de conversas novas)
// @Description Último aviso de restrição recebido do WhatsApp ("reachout timelock": a conta fica impedida de abrir conversas novas por um tempo). O mesmo aviso chega como webhook AccountRestriction (grupo de eventos CONNECTION). O WhatsApp só avisa, não há consulta na hora: sem aviso gravado, active=false. Restrição com endsAt já passado volta como active=false.
// @Tags Instance
// @Produce json
// @Param apikey header string true "Token da instância"
// @Param instanceId path string true "ID da instância"
// @Success 200 {object} gin.H "{\"restriction\":{\"instanceId\":\"...\",\"active\":true,\"enforcementType\":\"...\",\"endsAt\":\"2026-12-04T15:00:00Z\"}}"
// @Failure 403 {object} gin.H "instanceId de outra instância"
// @Router /instance/restriction/{instanceId} [get]
func (s *Service) Handler(c *gin.Context) {
	instanceId := c.Param("instanceId")
	v, ok := c.Get("instance")
	inst, _ := v.(*instance_model.Instance)
	if !ok || inst == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return
	}
	if inst.Id != instanceId {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "instanceId does not match authenticated instance"})
		return
	}
	r, err := s.Get(instanceId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"restriction": r})
}

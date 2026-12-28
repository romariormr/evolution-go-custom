package chatwoot_model

import "time"

// ChatwootMessageMap liga uma mensagem enviada pelo agente no Chatwoot à
// mensagem correspondente no WhatsApp. É o que permite levar o recibo
// (entregue/lida) de volta para a mensagem certa no Chatwoot, inclusive depois
// de um reinício. Linhas antigas são apagadas (ver ChatwootMessageMapRetention).
type ChatwootMessageMap struct {
	InstanceId             string `gorm:"type:uuid;primaryKey"`
	WaMessageId            string `gorm:"primaryKey"`
	ChatwootConversationId string `gorm:"not null"`
	ChatwootMessageId      string `gorm:"not null"`

	// StatusRank é o último status levado ao Chatwoot: 1 enviada, 2 entregue,
	// 3 lida. Só avança.
	StatusRank int `gorm:"not null;default:1"`

	CreatedAt time.Time `gorm:"autoCreateTime;index"`
}

// ChatwootMessageMapRetention é por quanto tempo um recibo ainda encontra a
// mensagem no Chatwoot.
const ChatwootMessageMapRetention = 30 * 24 * time.Hour

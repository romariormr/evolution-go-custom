package chatwoot_service

import (
	"sync"
	"time"

	chatwoot_model "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/model"
	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
	"github.com/gomessguii/logger"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// Status aceitos pelo Chatwoot em PATCH .../messages/{id}.
const (
	messageStatusDelivered = "delivered"
	messageStatusRead      = "read"
	messageStatusFailed    = "failed"

	rankSent      = 1
	rankDelivered = 2
	rankRead      = 3
)

// receiptRank traduz o recibo do WhatsApp. 0 = recibo que não interessa.
func receiptRank(t types.ReceiptType) int {
	switch t {
	case types.ReceiptTypeDelivered:
		return rankDelivered
	case types.ReceiptTypeRead, types.ReceiptTypePlayed:
		return rankRead
	}
	return 0
}

func statusForRank(rank int) string {
	if rank >= rankRead {
		return messageStatusRead
	}
	return messageStatusDelivered
}

// pendingReceipts segura por pouco tempo os recibos sem mapeamento. O aparelho do
// contato pode confirmar antes de o envio terminar de gravar o mapeamento; quem
// grava consulta aqui em seguida, então o recibo não se perde.
type pendingReceipts struct {
	mu    sync.Mutex
	items map[string]pendingReceipt
}

type pendingReceipt struct {
	rank int
	at   time.Time
}

const pendingReceiptTTL = time.Minute

func (p *pendingReceipts) put(key string, rank int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.items == nil {
		p.items = map[string]pendingReceipt{}
	}
	// Limpeza ocasional: sem isso, recibos de mensagens que não vieram do
	// Chatwoot ficariam na memória para sempre.
	if len(p.items) >= 1000 {
		for k, v := range p.items {
			if now.Sub(v.at) > pendingReceiptTTL {
				delete(p.items, k)
			}
		}
	}
	if rank > p.items[key].rank {
		p.items[key] = pendingReceipt{rank: rank, at: now}
	}
}

func (p *pendingReceipts) take(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	rank := p.items[key].rank
	delete(p.items, key)
	return rank
}

// OnReceipt leva o recibo do WhatsApp (entregue/lida) para a mensagem no Chatwoot.
// Grupos ficam de fora: cada participante manda o seu recibo e o Chatwoot só tem
// um status por mensagem.
func (s *chatwootService) OnReceipt(instance *instance_model.Instance, evt *events.Receipt) {
	if instance == nil || evt == nil || evt.IsGroup || len(evt.MessageIDs) == 0 {
		return
	}
	rank := receiptRank(evt.Type)
	if rank == 0 {
		return
	}
	cfg, err := s.repo.GetByInstanceId(instance.Id)
	if err != nil || !cfg.Enabled {
		return
	}
	ids := make([]string, 0, len(evt.MessageIDs))
	for _, id := range evt.MessageIDs {
		// Guarda ANTES de consultar o banco: ver pendingReceipts.
		s.pending.put(instance.Id+"|"+string(id), rank)
		ids = append(ids, string(id))
	}
	s.advanceStatus(cfg, ids, rank)
}

func (s *chatwootService) advanceStatus(cfg *chatwoot_model.ChatwootConfig, waMessageIds []string, rank int) {
	changed, err := s.messageMapRepo.Advance(cfg.InstanceId, waMessageIds, rank)
	if err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao gravar recibo: %v", cfg.InstanceId, err)
		return
	}
	for _, m := range changed {
		if err := s.client.UpdateMessageStatus(cfg.Url, cfg.AccountId, cfg.Token, m.ChatwootConversationId, m.ChatwootMessageId, statusForRank(rank), ""); err != nil {
			logger.LogWarn("[%s] chatwoot: falha ao atualizar status da mensagem %s: %v", cfg.InstanceId, m.ChatwootMessageId, err)
		}
	}
}

// trackMessage grava o vínculo WhatsApp -> Chatwoot e aplica o recibo que
// eventualmente já tenha chegado.
func (s *chatwootService) trackMessage(cfg *chatwoot_model.ChatwootConfig, conversationId, messageId, waMessageId string) {
	if messageId == "" || waMessageId == "" {
		return
	}
	err := s.messageMapRepo.Save(&chatwoot_model.ChatwootMessageMap{
		InstanceId:             cfg.InstanceId,
		WaMessageId:            waMessageId,
		ChatwootConversationId: conversationId,
		ChatwootMessageId:      messageId,
		StatusRank:             rankSent,
	})
	if err != nil {
		logger.LogWarn("[%s] chatwoot: envio ok mas falha ao mapear a mensagem %s: %v", cfg.InstanceId, messageId, err)
		return
	}
	if rank := s.pending.take(cfg.InstanceId + "|" + waMessageId); rank > 0 {
		s.advanceStatus(cfg, []string{waMessageId}, rank)
	}
}

// markFailed mostra ao agente, na própria mensagem, que ela não saiu.
func (s *chatwootService) markFailed(cfg *chatwoot_model.ChatwootConfig, conversationId, messageId string, cause error) {
	if messageId == "" {
		return
	}
	if err := s.client.UpdateMessageStatus(cfg.Url, cfg.AccountId, cfg.Token, conversationId, messageId, messageStatusFailed, cause.Error()); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao marcar a mensagem %s como não enviada: %v", cfg.InstanceId, messageId, err)
	}
}

// StartCleanup apaga periodicamente os vínculos de mensagens antigas.
func (s *chatwootService) StartCleanup() {
	go func() {
		for {
			if err := s.messageMapRepo.DeleteOlderThan(time.Now().Add(-chatwoot_model.ChatwootMessageMapRetention)); err != nil {
				logger.LogWarn("chatwoot: limpeza dos vínculos de mensagem: %v", err)
			}
			time.Sleep(12 * time.Hour)
		}
	}()
}

// replyQueue processa as respostas do agente fora da requisição do webhook, uma
// por vez e na ordem em cada conversa. O Chatwoot só espera 5 segundos pelo
// webhook e depois marca a mensagem como falha, mesmo que ela saia em seguida.
type replyQueue struct {
	mu    sync.Mutex
	tails map[string]chan struct{}
}

func (q *replyQueue) run(key string, job func()) {
	done := make(chan struct{})
	q.mu.Lock()
	if q.tails == nil {
		q.tails = map[string]chan struct{}{}
	}
	prev := q.tails[key]
	q.tails[key] = done
	q.mu.Unlock()

	go func() {
		if prev != nil {
			<-prev
		}
		defer func() {
			if r := recover(); r != nil {
				logger.LogError("chatwoot: erro inesperado ao processar resposta do agente: %v", r)
			}
			q.mu.Lock()
			if q.tails[key] == done {
				delete(q.tails, key)
			}
			q.mu.Unlock()
			close(done)
		}()
		job()
	}()
}

// QueueAgentReply enfileira a resposta do agente e volta na hora.
func (s *chatwootService) QueueAgentReply(instanceId, chatwootConversationId string, reply AgentReplyStruct) {
	s.replies.run(instanceId+"|"+chatwootConversationId, func() {
		if err := s.HandleAgentReply(instanceId, chatwootConversationId, reply); err != nil {
			logger.LogWarn("[%s] chatwoot: resposta do agente não enviada (conversa %s): %v", instanceId, chatwootConversationId, err)
		}
	})
}

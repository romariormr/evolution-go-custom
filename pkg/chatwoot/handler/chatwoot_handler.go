package chatwoot_handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	chatwoot_service "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/service"
	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ensureSameInstance garante que o :instanceId do path é a instância autenticada
// pelo apikey (ctx "instance", posto pelo middleware Auth). Sem isso, qualquer
// apikey de instância mexeria na config de Chatwoot de outra instância só trocando
// o id na URL (F2 — IDOR). Já responde e retorna false se divergir.
func ensureSameInstance(ctx *gin.Context, instanceId string) bool {
	v, ok := ctx.Get("instance")
	if !ok {
		ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return false
	}
	inst, ok := v.(*instance_model.Instance)
	if !ok || inst == nil {
		ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "not authorized"})
		return false
	}
	if inst.Id != instanceId {
		ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "instanceId does not match authenticated instance"})
		return false
	}
	return true
}

// publicBaseURL monta a URL pública por onde esta requisição chegou (o manager
// acessa pelo domínio público, atrás do Traefik). Usada pra configurar sozinho o
// webhook da inbox do Chatwoot quando SERVER_URL não está definido — assim o
// caminho de volta (resposta do agente -> WhatsApp) não exige configuração manual.
func publicBaseURL(ctx *gin.Context) string {
	scheme := ctx.GetHeader("X-Forwarded-Proto")
	if scheme == "" {
		if ctx.Request.TLS != nil {
			scheme = "https"
		} else {
			scheme = "http"
		}
	}
	host := ctx.GetHeader("X-Forwarded-Host")
	if host == "" {
		host = ctx.Request.Host
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

type ChatwootHandler interface {
	GetConfig(ctx *gin.Context)
	SetConfig(ctx *gin.Context)
	DeleteConfig(ctx *gin.Context)
	ResetStatusConversation(ctx *gin.Context)
	Webhook(ctx *gin.Context)
}

type chatwootHandler struct {
	service chatwoot_service.ChatwootService
}

func NewChatwootHandler(service chatwoot_service.ChatwootService) ChatwootHandler {
	return &chatwootHandler{service: service}
}

// GetConfig retorna a config de Chatwoot da instância.
// @Summary Busca a config de Chatwoot de uma instância
// @Tags Chatwoot
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Success 200 {object} chatwoot_model.ChatwootConfig
// @Failure 404 {object} gin.H "Config não encontrada"
// @Router /instance/chatwoot/{instanceId} [get]
func (h *chatwootHandler) GetConfig(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}

	if !ensureSameInstance(ctx, instanceId) {
		return
	}

	cfg, err := h.service.GetConfig(instanceId)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			ctx.JSON(http.StatusNotFound, gin.H{"error": "chatwoot config not found for this instance"})
			return
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, cfg)
}

// SetConfig cria ou atualiza a config de Chatwoot da instância.
// @Summary Cria/atualiza a config de Chatwoot de uma instância
// @Tags Chatwoot
// @Accept json
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Param config body chatwoot_service.SetConfigStruct true "Config do Chatwoot"
// @Success 200 {object} chatwoot_model.ChatwootConfig
// @Failure 400 {object} gin.H "Erro de validação"
// @Router /instance/chatwoot/{instanceId} [post]
func (h *chatwootHandler) SetConfig(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}

	if !ensureSameInstance(ctx, instanceId) {
		return
	}

	var input chatwoot_service.SetConfigStruct
	if err := ctx.ShouldBindJSON(&input); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cfg, inboxWarning, err := h.service.SetConfig(instanceId, input, publicBaseURL(ctx))
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	response := gin.H{"config": cfg}
	if inboxWarning != "" {
		response["warning"] = inboxWarning
	}
	ctx.JSON(http.StatusOK, response)
}

// DeleteConfig remove a config de Chatwoot da instância (desativa a integração).
// @Summary Remove a config de Chatwoot de uma instância
// @Tags Chatwoot
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Success 200 {object} gin.H
// @Router /instance/chatwoot/{instanceId} [delete]
func (h *chatwootHandler) DeleteConfig(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}

	if !ensureSameInstance(ctx, instanceId) {
		return
	}

	if err := h.service.DeleteConfig(instanceId); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "chatwoot config removed"})
}

// ResetStatusConversation esquece a conversa de status cacheada (QR code / aviso de
// conexão) dessa instância, sem mexer no resto da config — usar se ela ficou
// associada ao contato errado no Chatwoot. Próxima notificação cria uma nova.
// @Summary Reseta a conversa de status (QR/conexão) de uma instância
// @Tags Chatwoot
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Success 200 {object} gin.H
// @Router /instance/chatwoot/{instanceId}/reset-status [post]
func (h *chatwootHandler) ResetStatusConversation(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}

	if !ensureSameInstance(ctx, instanceId) {
		return
	}

	if err := h.service.ResetStatusConversation(instanceId); err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	ctx.JSON(http.StatusOK, gin.H{"message": "status conversation reset"})
}

type chatwootWebhookPayload struct {
	Id          int    `json:"id"`
	Event       string `json:"event"`
	MessageType string `json:"message_type"`
	Private     bool   `json:"private"`
	Content     string `json:"content"`
	ContentType string `json:"content_type"`
	// Cru de propósito: o formato muda conforme o content_type (ver replyOptions).
	ContentAttributes json.RawMessage `json:"content_attributes"`
	// SourceId identifica a origem da mensagem. As que o Evolution GO espelha do
	// WhatsApp vêm com "WAID:<id>" — precisam ser ignoradas aqui, senão o webhook
	// reenviaria pro contato a mensagem que acabou de chegar do WhatsApp (loop).
	SourceId     string `json:"source_id"`
	Conversation struct {
		Id int `json:"id"`
		// Meta.Sender é o CONTATO da conversa (não o agente). Necessário quando a
		// conversa foi aberta pelo agente no Chatwoot e o evo-go ainda não a
		// conhece: é daqui que sai o telefone/JID de destino.
		Meta struct {
			Sender struct {
				Id          int    `json:"id"`
				Identifier  string `json:"identifier"`
				PhoneNumber string `json:"phone_number"`
			} `json:"sender"`
		} `json:"meta"`
	} `json:"conversation"`
	Sender struct {
		Type string `json:"type"`
		Name string `json:"name"`
	} `json:"sender"`
	Attachments []struct {
		DataUrl  string `json:"data_url"`
		FileType string `json:"file_type"`
	} `json:"attachments"`
}

// replyOptions extrai as opções de uma mensagem "input_select". Fora do formato
// esperado, a mensagem segue como texto comum.
func (p chatwootWebhookPayload) replyOptions() []chatwoot_service.ReplyOption {
	if p.ContentType != "input_select" {
		return nil
	}
	var attrs struct {
		Items []struct {
			Title string `json:"title"`
			Value any    `json:"value"`
		} `json:"items"`
	}
	if err := json.Unmarshal(p.ContentAttributes, &attrs); err != nil {
		return nil
	}
	var options []chatwoot_service.ReplyOption
	for _, item := range attrs.Items {
		if item.Title == "" {
			continue
		}
		value := item.Title
		if item.Value != nil && item.Value != "" {
			value = fmt.Sprint(item.Value)
		}
		options = append(options, chatwoot_service.ReplyOption{Title: item.Title, Value: value})
	}
	return options
}

// Webhook recebe os eventos do Chatwoot (configurado na inbox: Settings ->
// Configuration -> Webhook URL). Rota PÚBLICA, sem o middleware de apikey —
// o Chatwoot não manda esse header. Sempre responde 200 (mesmo em no-op) pra
// não entrar em retry-loop do lado do Chatwoot.
//
// A rota exige ?token=<CHATWOOT_WEBHOOK_SECRET> quando esse env está definido (ver
// main.go); SetConfig já grava a URL com o token na inbox. ⚠️ Sem o env, quem
// souber a URL consegue mandar mensagem pelo WhatsApp da instância.
// @Summary Recebe webhook do Chatwoot (resposta do agente)
// @Tags Chatwoot
// @Accept json
// @Produce json
// @Param instanceId path string true "Instance ID"
// @Success 200 {object} gin.H
// @Router /instance/chatwoot/webhook/{instanceId} [post]
func (h *chatwootHandler) Webhook(ctx *gin.Context) {
	instanceId := ctx.Param("instanceId")
	if instanceId == "" {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": "instanceId is required"})
		return
	}

	var payload chatwootWebhookPayload
	if err := ctx.ShouldBindJSON(&payload); err != nil {
		ctx.JSON(http.StatusOK, gin.H{"message": "ignored (invalid payload)"})
		return
	}

	if payload.Event != "message_created" || payload.MessageType != "outgoing" || payload.Private || payload.Sender.Type != "user" {
		ctx.JSON(http.StatusOK, gin.H{"message": "ignored"})
		return
	}

	// Espelho de mensagem que veio do próprio WhatsApp — não reenviar (loop).
	if strings.HasPrefix(payload.SourceId, "WAID:") {
		ctx.JSON(http.StatusOK, gin.H{"message": "ignored (echo do whatsapp)"})
		return
	}

	attachments := make([]chatwoot_service.AgentReplyAttachment, 0, len(payload.Attachments))
	for _, a := range payload.Attachments {
		if a.DataUrl == "" {
			continue
		}
		attachments = append(attachments, chatwoot_service.AgentReplyAttachment{DataUrl: a.DataUrl, FileType: a.FileType})
	}

	conversationId := fmt.Sprintf("%d", payload.Conversation.Id)
	contact := payload.Conversation.Meta.Sender
	contactId := ""
	if contact.Id != 0 {
		contactId = fmt.Sprintf("%d", contact.Id)
	}
	messageId := ""
	if payload.Id != 0 {
		messageId = fmt.Sprintf("%d", payload.Id)
	}
	reply := chatwoot_service.AgentReplyStruct{
		MessageId:         messageId,
		Content:           payload.Content,
		SenderName:        payload.Sender.Name,
		Attachments:       attachments,
		Options:           payload.replyOptions(),
		ContactId:         contactId,
		ContactIdentifier: contact.Identifier,
		ContactPhone:      contact.PhoneNumber,
	}
	// Responde na hora e envia em segundo plano: o Chatwoot espera só 5s e depois
	// marca a mensagem como falha. Erro de envio volta como status da mensagem.
	h.service.QueueAgentReply(instanceId, conversationId, reply)

	ctx.JSON(http.StatusOK, gin.H{"message": "queued"})
}

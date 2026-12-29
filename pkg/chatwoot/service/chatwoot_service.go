package chatwoot_service

import (
	"errors"
	"fmt"
	"github.com/EvolutionAPI/evolution-go/pkg/safefetch"
	"io"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	chatwoot_client "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/client"
	chatwoot_model "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/model"
	chatwoot_repository "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/repository"
	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
	instance_repository "github.com/EvolutionAPI/evolution-go/pkg/instance/repository"
	"github.com/gomessguii/logger"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// SetConfigStruct é o payload aceito em POST /instance/chatwoot/:instanceId.
type SetConfigStruct struct {
	Enabled                 bool   `json:"enabled"`
	Url                     string `json:"url"`
	AccountId               string `json:"accountId"`
	Token                   string `json:"token"`
	SignMsg                 bool   `json:"signMsg"`
	NameInbox               string `json:"nameInbox"`
	Organization            string `json:"organization"`
	Logo                    string `json:"logo"`
	ConversationPending     bool   `json:"conversationPending"`
	ReopenConversation      bool   `json:"reopenConversation"`
	ImportContacts          bool   `json:"importContacts"`
	ImportMessages          bool   `json:"importMessages"`
	DaysLimitImportMessages int    `json:"daysLimitImportMessages"`
	AutoCreate              bool   `json:"autoCreate"`
	IgnoreGroups            bool   `json:"ignoreGroups"`

	// InboxId liga a instância a uma inbox (tipo API) que já existe no Chatwoot, em
	// vez de criar outra. Vazio mantém a inbox atual ou, com AutoCreate, cria uma.
	InboxId string `json:"inboxId"`
}

type ChatwootService interface {
	GetConfig(instanceId string) (*chatwoot_model.ChatwootConfig, error)
	// SetConfig salva a config e, se AutoCreate=true e ainda não existe inbox, tenta
	// criá-la no Chatwoot. Falha na criação da inbox NÃO impede o save da config —
	// erro vem em warning separado pro chamador decidir o que mostrar.
	// publicBaseURL é a URL pública por onde este serviço foi chamado (derivada da
	// requisição). Serve de fallback pro webhook da inbox quando SERVER_URL não
	// está definido — assim o caminho de volta se configura sozinho.
	SetConfig(instanceId string, input SetConfigStruct, publicBaseURL string) (cfg *chatwoot_model.ChatwootConfig, inboxWarning string, err error)
	DeleteConfig(instanceId string) error

	// NotifyQrCode posta o QR code recém-gerado na conversa de status da instância no
	// Chatwoot (cria contato+conversa na primeira vez). No-op silencioso se a
	// instância não tem Chatwoot habilitado/configurado — chamado a cada QR code
	// gerado, não pode travar nem logar como erro o caso comum de "não configurado".
	NotifyQrCode(instanceId string, qrPNG []byte, code string) error

	// NotifyConnected avisa na conversa de status que o QR code postado ali foi lido.
	// Reconexão comum (queda de rede, reinício) não posta nada nem cria conversa: a
	// inbox é a fila de atendimento da equipe.
	NotifyConnected(instanceId string) error

	// ConversationHasAgent diz se a conversa desse JID no Chatwoot está aberta e
	// atribuída a um agente — usado pelo auto-reply pra não responder por cima de
	// um atendimento humano. Sem Chatwoot/sem conversa = false.
	ConversationHasAgent(instanceId, jid string) (bool, error)

	// ResetStatusConversation esquece a conversa de status cacheada (QrConversationId)
	// pra essa instância, sem mexer no resto da config. Próxima notificação cria
	// uma conversa nova do zero. Usar quando a conversa cacheada ficou associada
	// ao contato errado (ver ClearQrConversation).
	ResetStatusConversation(instanceId string) error

	// NotifyIncomingMessage repassa uma mensagem de texto recebida no WhatsApp pro
	// Chatwoot, criando contato/conversa do contato real (por JID) se ainda não
	// existir. No-op silencioso se a instância não tem Chatwoot habilitado.
	// waMsgID evita gravar duas vezes a mesma mensagem (ver onceInbox).
	NotifyIncomingMessage(instanceId, jid, senderName, text, groupName, waMsgID string) error

	// NotifyIncomingMedia é a versão do NotifyIncomingMessage pra mídia (imagem,
	// áudio, vídeo, documento) — mimeType é o Content-Type real (ex.: "audio/ogg"),
	// necessário pro Chatwoot renderizar o anexo certo (player de áudio/vídeo/
	// imagem) em vez de link de download genérico.
	NotifyIncomingMedia(instanceId, jid, senderName string, data []byte, mimeType, filename, caption, groupName, waMsgID string) error

	// NotifyOutgoingMessage espelha no Chatwoot uma mensagem que SAIU do próprio
	// WhatsApp (fromMe) — ex.: o operador respondeu pelo celular. Entra como
	// "outgoing" na conversa do contato, marcada com source_id "WAID:<id>" pro
	// webhook do Chatwoot não reenviar de volta. Envios feitos pelo próprio agente
	// no Chatwoot são ignorados (já estão lá) pelo waMsgID.
	NotifyOutgoingMessage(instanceId, jid, contactName, text, groupName, waMsgID string) error

	// NotifyOutgoingMedia é a versão de mídia do NotifyOutgoingMessage.
	NotifyOutgoingMedia(instanceId, jid, contactName string, data []byte, mimeType, filename, caption, groupName, waMsgID string) error

	// HandleAgentReply processa o webhook do Chatwoot quando um agente responde
	// numa conversa — resolve o JID a partir da conversa e reenvia pro WhatsApp
	// via MessageSender. No-op silencioso se a conversa não corresponde a um
	// contato real conhecido (ex.: é a conversa de status QR/conexão).
	HandleAgentReply(instanceId, chatwootConversationId string, reply AgentReplyStruct) error

	// QueueAgentReply faz o HandleAgentReply em segundo plano, na ordem de cada
	// conversa. É o que o webhook usa (ver replyQueue).
	QueueAgentReply(instanceId, chatwootConversationId string, reply AgentReplyStruct)

	// OnReceipt leva os recibos (entregue/lida) para a mensagem no Chatwoot.
	OnReceipt(instance *instance_model.Instance, evt *events.Receipt)

	// StartCleanup inicia a limpeza periódica dos vínculos de mensagem.
	StartCleanup()

	// SetSender injeta o MessageSender depois da construção — necessário porque
	// send_service depende de whatsmeow_service, que depende de chatwoot_service
	// (pro fluxo de entrada), então não dá pra passar isso no construtor sem
	// criar um ciclo de inicialização em main.go.
	SetSender(sender MessageSender)
	// SetJIDResolver injeta a troca telefone <-> LID do whatsmeow (vazio = não sabe).
	SetJIDResolver(f func(instanceId string, j types.JID) types.JID)
}

// MessageSender é a única coisa que chatwoot_service precisa do sendMessage
// pra devolver a resposta do agente pro WhatsApp — interface local (em vez de
// importar pkg/sendMessage/service direto) pra evitar ciclo de import:
// sendMessage -> whatsmeow -> chatwoot -> sendMessage.
// Retornam o ID da mensagem no WhatsApp — usado pra marcar o que foi enviado
// pelo próprio agente e ignorar o eco quando ele volta como fromMe (anti-loop) —
// e o JID de destino já resolvido pelo WhatsApp (ex.: com/sem o 9º dígito), usado
// pra mapear conversas abertas pelo agente no Chatwoot.
type MessageSender interface {
	SendText(number, text string, instance *instance_model.Instance) (msgID string, chatJID string, err error)
	// SendMedia manda um arquivo — mediaType é "image"/"video"/"audio"/"document"
	// (mesma nomenclatura do endpoint /send/media já existente).
	SendMedia(number string, data []byte, mediaType, filename, caption string, instance *instance_model.Instance) (msgID string, chatJID string, err error)
	// SendOptions manda o texto com opções clicáveis (botões ou lista, conforme a
	// quantidade).
	SendOptions(number, text string, options []ReplyOption, instance *instance_model.Instance) (msgID string, chatJID string, err error)
}

// AgentReplyStruct é o que o handler do webhook do Chatwoot extrai do payload
// pra passar pro HandleAgentReply.
type AgentReplyStruct struct {
	// MessageId é o id da mensagem no Chatwoot, usado para devolver o status.
	MessageId   string
	Content     string
	SenderName  string
	Attachments []AgentReplyAttachment
	// Options vem de mensagem "input_select" do Chatwoot (menu criado por API/bot).
	Options []ReplyOption

	// Contato da conversa, como o Chatwoot manda no webhook
	// (conversation.meta.sender). Usado quando a conversa foi aberta pelo agente
	// no Chatwoot e ainda não existe no nosso cache (contact_maps).
	ContactId         string
	ContactIdentifier string
	ContactPhone      string
}

// ReplyOption é um item do input_select: Title aparece para o contato, Value é o id.
type ReplyOption struct {
	Title string
	Value string
}

// maxListOptions é o limite de linhas de uma lista no WhatsApp.
const maxListOptions = 10

// optionsAsText é o menu escrito, para quando não dá para enviar opções clicáveis.
func optionsAsText(content string, options []ReplyOption) string {
	var b strings.Builder
	b.WriteString(content + "\n")
	for i, o := range options {
		fmt.Fprintf(&b, "\n*%d* - %s", i+1, o.Title)
	}
	return b.String()
}

type AgentReplyAttachment struct {
	DataUrl  string
	FileType string // "image", "audio", "video", "file" (nomenclatura do Chatwoot)
}

// Contato sintético usado só pra carregar a conversa de status (QR code, conectado)
// dentro do Chatwoot — não é um contato real do WhatsApp.
const statusContactName = "Gerador de QR"

const (
	qrCodeCaption    = "Para conectar o WhatsApp, leia este QR code no celular: Aparelhos conectados > Conectar aparelho. Ele vale por poucos segundos; use sempre o mais recente."
	connectedMessage = "✅ WhatsApp conectado."
)

// statusContactPhone precisa ser único por CONTA no Chatwoot (ele rejeita
// phone_number duplicado) e válido em E.164 (rejeita "+00073", por exemplo,
// com "Phone number should be in e164 format") — se duas instâncias
// apontarem pra mesma conta, cada uma precisa do seu próprio número
// sintético. Deriva do inboxId (que já é único dentro da conta) prefixado
// com um DDI+DDD plausível em vez de um valor fixo.
func statusContactPhone(inboxId string) string {
	return fmt.Sprintf("+1555%s", inboxId)
}

// agentSentIDs guarda os IDs das mensagens que o PRÓPRIO agente enviou pelo
// Chatwoot (HandleAgentReply). Quando o WhatsApp devolve esse envio como evento
// fromMe, o ID bate aqui e a mensagem NÃO é reposta no Chatwoot — senão a
// resposta que o agente acabou de digitar apareceria duplicada.
var agentSentIDs sync.Map // waMessageID -> time.Time

const agentSentTTL = 10 * time.Minute

// markAgentSent registra um envio do agente. Aproveita pra expirar entradas
// antigas (roda pouco: só quando o agente responde).
func markAgentSent(waMsgID string) {
	now := time.Now()
	agentSentIDs.Range(func(k, v any) bool {
		if t, ok := v.(time.Time); ok && now.Sub(t) > agentSentTTL {
			agentSentIDs.Delete(k)
		}
		return true
	})
	if waMsgID != "" {
		agentSentIDs.Store(waMsgID, now)
	}
}

// consumeAgentSent devolve true (e limpa) se esse ID foi enviado pelo agente.
func consumeAgentSent(waMsgID string) bool {
	if waMsgID == "" {
		return false
	}
	if _, ok := agentSentIDs.Load(waMsgID); ok {
		agentSentIDs.Delete(waMsgID)
		return true
	}
	return false
}

type chatwootService struct {
	repo           chatwoot_repository.ChatwootRepository
	contactMapRepo chatwoot_repository.ChatwootContactMapRepository
	messageMapRepo chatwoot_repository.ChatwootMessageMapRepository
	instanceRepo   instance_repository.InstanceRepository
	client         *chatwoot_client.Client
	sender         MessageSender
	altJID         func(instanceId string, j types.JID) types.JID

	// serverURL é a URL pública deste Evolution GO (env SERVER_URL), usada pra
	// montar o webhook_url da inbox no Chatwoot (resposta do agente -> WhatsApp
	// automática). Vazio = não seta webhook (usuário configura manual).
	serverURL string

	// webhookSecret é o CHATWOOT_WEBHOOK_SECRET (vazio = rota aberta).
	webhookSecret string

	// download baixa o anexo do agente; campo só para os testes trocarem.
	download func(AgentReplyAttachment) (data []byte, mediaType, filename string, err error)

	pending pendingReceipts
	replies replyQueue

	// contactLocks serializa find-or-create por (instanceId, jid) — sem isso,
	// duas mensagens quase simultâneas do mesmo contato podem criar dois
	// contatos/conversas duplicados no Chatwoot (bug real que o evolution-api
	// original já teve que corrigir: "Chatwoot contact duplication during
	// import"). Chave = instanceId+"|"+jid, valor = *sync.Mutex.
	contactLocks sync.Map

	// seen descarta a segunda entrega da mesma mensagem do WhatsApp.
	seen onceInbox

	// qrPosted marca as instâncias com QR code postado no Chatwoot e ainda não lido.
	qrPosted sync.Map
}

func NewChatwootService(repo chatwoot_repository.ChatwootRepository, contactMapRepo chatwoot_repository.ChatwootContactMapRepository, messageMapRepo chatwoot_repository.ChatwootMessageMapRepository, instanceRepo instance_repository.InstanceRepository, serverURL, webhookSecret string) ChatwootService {
	return &chatwootService{
		repo:           repo,
		contactMapRepo: contactMapRepo,
		messageMapRepo: messageMapRepo,
		instanceRepo:   instanceRepo,
		client:         chatwoot_client.NewClient(),
		serverURL:      serverURL,
		webhookSecret:  webhookSecret,
		download:       downloadChatwootAttachment,
	}
}

func (s *chatwootService) SetSender(sender MessageSender) {
	s.sender = sender
}

func (s *chatwootService) SetJIDResolver(f func(instanceId string, j types.JID) types.JID) {
	s.altJID = f
}

// altIdentifiers devolve o LID de um contato conhecido pelo telefone: integrações
// anteriores podem ter guardado o contato só pelo LID.
func (s *chatwootService) altIdentifiers(instanceId, jid string) []string {
	if s.altJID == nil {
		return nil
	}
	parsed, err := types.ParseJID(jid)
	if err != nil || parsed.Server != types.DefaultUserServer {
		return nil
	}
	alt := s.altJID(instanceId, parsed.ToNonAD())
	if alt.IsEmpty() {
		return nil
	}
	return []string{alt.ToNonAD().String()}
}

func (s *chatwootService) lockContact(instanceId, jid string) func() {
	key := instanceId + "|" + jid
	value, _ := s.contactLocks.LoadOrStore(key, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *chatwootService) GetConfig(instanceId string) (*chatwoot_model.ChatwootConfig, error) {
	return s.repo.GetByInstanceId(instanceId)
}

func (s *chatwootService) SetConfig(instanceId string, input SetConfigStruct, publicBaseURL string) (*chatwoot_model.ChatwootConfig, string, error) {
	if _, err := s.instanceRepo.GetInstanceByID(instanceId); err != nil {
		return nil, "", fmt.Errorf("instância não encontrada: %w", err)
	}

	if input.Enabled {
		if input.Url == "" || input.AccountId == "" || input.Token == "" {
			return nil, "", fmt.Errorf("url, accountId e token são obrigatórios quando enabled=true")
		}
	}

	cfg := &chatwoot_model.ChatwootConfig{
		InstanceId:              instanceId,
		Enabled:                 input.Enabled,
		Url:                     input.Url,
		AccountId:               input.AccountId,
		Token:                   input.Token,
		SignMsg:                 input.SignMsg,
		NameInbox:               input.NameInbox,
		Organization:            input.Organization,
		Logo:                    input.Logo,
		ConversationPending:     input.ConversationPending,
		ReopenConversation:      input.ReopenConversation,
		ImportContacts:          input.ImportContacts,
		ImportMessages:          input.ImportMessages,
		DaysLimitImportMessages: input.DaysLimitImportMessages,
		AutoCreate:              input.AutoCreate,
		IgnoreGroups:            input.IgnoreGroups,
	}

	previousInbox := ""
	if saved, err := s.repo.GetByInstanceId(instanceId); err == nil {
		previousInbox = saved.InboxId
	}
	chosenInbox := strings.TrimSpace(input.InboxId)
	if chosenInbox == "" {
		chosenInbox = previousInbox
	}

	// Confere a inbox antes de salvar. Uma inbox NOVA informada pelo usuário precisa
	// existir e ser do tipo API; já a que estava salva pode ter sido apagada no
	// Chatwoot — com AutoCreate ela é recriada (sem isso o id órfão dava 404 em
	// toda mensagem). Falha de rede com a inbox já salva mantém o que está.
	recreate := false
	if cfg.Enabled && chosenInbox != "" {
		inboxType, err := s.client.InboxType(cfg.Url, cfg.AccountId, cfg.Token, chosenInbox)
		isNew := chosenInbox != previousInbox
		switch {
		case err == nil && inboxType != chatwoot_client.InboxTypeAPI:
			return nil, "", fmt.Errorf("a inbox %s não é do tipo API (%s)", chosenInbox, inboxType)
		case errors.Is(err, chatwoot_client.ErrNotFound) && isNew:
			return nil, "", fmt.Errorf("a inbox %s não existe na conta %s do Chatwoot", chosenInbox, cfg.AccountId)
		case errors.Is(err, chatwoot_client.ErrNotFound):
			recreate = cfg.AutoCreate
		case err != nil && isNew:
			return nil, "", fmt.Errorf("não foi possível verificar a inbox %s: %w", chosenInbox, err)
		case err != nil:
			logger.LogWarn("[%s] chatwoot: não foi possível verificar a inbox %s (mantendo): %v", instanceId, chosenInbox, err)
		}
	}
	cfg.InboxId = chosenInbox

	if err := s.repo.Upsert(cfg); err != nil {
		return nil, "", err
	}

	var inboxWarning string
	if cfg.Enabled {
		// URL pública deste serviço pro webhook de volta (resposta do agente ->
		// WhatsApp). Usa SERVER_URL quando definido; senão cai no host da própria
		// requisição que salvou a config (o manager acessa pelo domínio público),
		// pra não exigir configuração manual nenhuma.
		base := s.serverURL
		if base == "" {
			base = publicBaseURL
		}
		webhookURL := s.webhookURL(base, instanceId)

		if recreate || (cfg.InboxId == "" && cfg.AutoCreate) {
			if recreate {
				logger.LogWarn("[%s] chatwoot: inbox %s da config não existe mais no Chatwoot — recriando", instanceId, cfg.InboxId)
			}
			inboxName := cfg.NameInbox
			if inboxName == "" {
				inboxName = instanceId
			}
			inboxId, err := s.client.CreateInbox(cfg.Url, cfg.AccountId, cfg.Token, inboxName, webhookURL)
			if err != nil {
				logger.LogWarn("[%s] falha ao criar inbox no Chatwoot automaticamente: %v", instanceId, err)
				inboxWarning = fmt.Sprintf("config salva, mas não foi possível criar a inbox automaticamente no Chatwoot: %v", err)
			} else {
				cfg.InboxId = inboxId
				if err := s.repo.Upsert(cfg); err != nil {
					logger.LogWarn("[%s] inbox criada (id=%s) mas falha ao salvar inboxId: %v", instanceId, inboxId, err)
				}
			}
		}

		// Garante o webhook também na inbox que JÁ existia — webhook_url só é
		// aplicado na criação, então inbox antiga (ou recriada à mão no Chatwoot)
		// ficava sem caminho de volta e a resposta do agente nunca saía.
		if webhookURL != "" && cfg.InboxId != "" {
			if err := s.client.UpdateInboxWebhook(cfg.Url, cfg.AccountId, cfg.Token, cfg.InboxId, webhookURL); err != nil {
				logger.LogWarn("[%s] chatwoot: falha ao configurar webhook da inbox %s: %v", instanceId, cfg.InboxId, err)
				if inboxWarning == "" {
					inboxWarning = fmt.Sprintf("config salva, mas não foi possível apontar o webhook da inbox %s: %v", cfg.InboxId, err)
				}
			} else {
				logger.LogInfo("[%s] chatwoot: webhook da inbox %s configurado", instanceId, cfg.InboxId)
			}
		}
	}

	// A conversa de status (QR/conexão) pertence à inbox antiga: esquece para ser
	// recriada na inbox atual.
	if previousInbox != "" && cfg.InboxId != previousInbox {
		if err := s.repo.ClearQrConversation(instanceId); err != nil {
			logger.LogWarn("[%s] chatwoot: falha ao limpar a conversa de status: %v", instanceId, err)
		}
	}

	return cfg, inboxWarning, nil
}

// webhookURL monta o endereço que o Chatwoot chama quando o agente responde. Com
// CHATWOOT_WEBHOOK_SECRET definido, já inclui o token exigido pela rota — sem ele,
// salvar a config trocaria o endereço por um que a própria rota recusa.
func (s *chatwootService) webhookURL(base, instanceId string) string {
	if base == "" {
		return ""
	}
	u := fmt.Sprintf("%s/instance/chatwoot/webhook/%s", strings.TrimRight(base, "/"), instanceId)
	if s.webhookSecret != "" {
		u += "?token=" + url.QueryEscape(s.webhookSecret)
	}
	return u
}

func (s *chatwootService) DeleteConfig(instanceId string) error {
	return s.repo.Delete(instanceId)
}

func (s *chatwootService) ResetStatusConversation(instanceId string) error {
	return s.repo.ClearQrConversation(instanceId)
}

// ensureStatusConversation garante que existe a conversa (com o contato sintético)
// usada pra postar QR/status dessa instância, criando na primeira vez e cacheando
// o id pras próximas chamadas.
func (s *chatwootService) ensureStatusConversation(cfg *chatwoot_model.ChatwootConfig) (string, error) {
	if cfg.QrConversationId != "" {
		return cfg.QrConversationId, nil
	}

	contactId, sourceId, err := s.client.FindOrCreateContact(cfg.Url, cfg.AccountId, cfg.Token, cfg.InboxId, statusContactName, statusContactPhone(cfg.InboxId), fmt.Sprintf("evogo-qr-%s", cfg.InboxId))
	if err != nil {
		return "", fmt.Errorf("falha ao criar contato de status no chatwoot: %w", err)
	}

	conversationId, err := s.client.CreateConversation(cfg.Url, cfg.AccountId, cfg.Token, cfg.InboxId, sourceId, contactId)
	if err != nil {
		return "", fmt.Errorf("falha ao criar conversa de status no chatwoot: %w", err)
	}

	cfg.QrConversationId = conversationId
	if err := s.repo.Upsert(cfg); err != nil {
		logger.LogWarn("[%s] conversa de status criada (id=%s) mas falha ao cachear: %v", cfg.InstanceId, conversationId, err)
	}

	return conversationId, nil
}

func (s *chatwootService) NotifyQrCode(instanceId string, qrPNG []byte, code string) error {
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || !cfg.Enabled || cfg.InboxId == "" {
		return nil
	}

	// Antes do envio: o QR code também aparece no manager e pode ser lido enquanto a
	// imagem ainda sobe para o Chatwoot.
	s.qrPosted.Store(instanceId, true)

	conversationId, err := s.ensureStatusConversation(cfg)
	if err != nil {
		logger.LogWarn("[%s] chatwoot: %v", instanceId, err)
		return err
	}

	if err := s.client.SendMediaMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, qrPNG, "qrcode.png", "image/png", qrCodeCaption, "outgoing", ""); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao enviar QR code: %v", instanceId, err)
		return err
	}

	logger.LogInfo("[%s] chatwoot: QR code postado na conversa de status (conversation=%s)", instanceId, conversationId)
	return nil
}

func (s *chatwootService) NotifyConnected(instanceId string) error {
	if _, ok := s.qrPosted.LoadAndDelete(instanceId); !ok {
		return nil
	}
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || !cfg.Enabled || cfg.InboxId == "" || cfg.QrConversationId == "" {
		return nil
	}
	conversationId := cfg.QrConversationId

	if err := s.client.SendTextMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, connectedMessage, "outgoing", ""); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao enviar aviso de conexão: %v", instanceId, err)
		return err
	}

	logger.LogInfo("[%s] chatwoot: aviso de conexão postado na conversa de status (conversation=%s)", instanceId, conversationId)
	return nil
}

// jidToPhone extrai um telefone E.164-ish a partir de um JID do whatsmeow
// (ex.: "5511999999999:64@s.whatsapp.net" -> "+5511999999999"). Usa o mesmo
// identifier (JID completo) que a integração Node/Baileys já usa nessa
// mesma conta Chatwoot, pra ficar consistente.
func (s *chatwootService) ConversationHasAgent(instanceId, jid string) (bool, error) {
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || cfg == nil || !cfg.Enabled || cfg.InboxId == "" {
		return false, nil
	}
	mapping, err := s.contactMapRepo.GetByJid(instanceId, jid)
	if err != nil || mapping == nil || mapping.ChatwootConversationId == "" || mapping.InboxId != cfg.InboxId {
		return false, nil
	}
	assignee, status, err := s.client.ConversationAssignee(cfg.Url, cfg.AccountId, cfg.Token, mapping.ChatwootConversationId)
	if err != nil {
		if errors.Is(err, chatwoot_client.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return assignee != 0 && status != "resolved", nil
}

func jidToPhone(jid string) string {
	number := jid
	if at := strings.Index(number, "@"); at != -1 {
		number = number[:at]
	}
	if colon := strings.Index(number, ":"); colon != -1 {
		number = number[:colon]
	}
	return "+" + number
}

// isGroupJID diz se o JID é de um grupo do WhatsApp (@g.us).
func isGroupJID(jid string) bool {
	return strings.Contains(strings.ToLower(jid), "@g.us")
}

// groupContactName gera um nome estável pro contato que representa um grupo no
// Chatwoot (grupo não tem telefone). Ex.: "Grupo 385046". Ideal seria o assunto
// do grupo, mas ele não chega no fluxo de notificação — o sufixo do id mantém o
// contato estável e reconhecível.
func groupContactName(jid string) string {
	n := jid
	if at := strings.Index(n, "@"); at != -1 {
		n = n[:at]
	}
	if len(n) > 6 {
		n = n[len(n)-6:]
	}
	return "Grupo " + n
}

// isChatwootContactJID diz se o JID deve virar conversa no Chatwoot. Canais
// (@newsletter, broadcast one-way) e status NÃO são atendimento e ficam de fora.
// Grupos (@g.us) SÃO permitidos: viram uma conversa (contato por identifier +
// nome do grupo, sem telefone sintético — ver ensureRealContactConversation).
func isChatwootContactJID(jid string) bool {
	j := strings.ToLower(jid)
	if strings.Contains(j, "@newsletter") || strings.Contains(j, "@broadcast") {
		return false
	}
	return true
}

// ensureRealContactConversation garante contato+conversa de um contato REAL
// (por JID), reusando o cache em ChatwootContactMap. Travado por
// (instanceId, jid) pra evitar criar duplicado quando duas mensagens do
// mesmo contato chegam quase juntas.
func (s *chatwootService) ensureRealContactConversation(cfg *chatwoot_model.ChatwootConfig, jid, senderName, groupName string) (string, error) {
	unlock := s.lockContact(cfg.InstanceId, jid)
	defer unlock()

	// Só reaproveita a conversa cacheada se ela for da inbox ATUAL. Depois de
	// trocar/recriar a inbox, as conversas antigas vivem na inbox velha (às vezes
	// deletada) — reusá-las faz a mensagem sumir da vista. Cache de versões
	// anteriores vem com InboxId vazio e também é descartado (recria uma vez).
	if existing, err := s.contactMapRepo.GetByJid(cfg.InstanceId, jid); err == nil &&
		existing.ChatwootConversationId != "" && existing.InboxId == cfg.InboxId {
		return existing.ChatwootConversationId, nil
	}

	var name, phone string
	if isGroupJID(jid) {
		// Grupo não tem telefone: cria o contato só por identifier (JID) + nome do
		// grupo. Um "+telefone" sintético (ex.: +120363...) seria E.164 inválido e
		// o Chatwoot recusaria (404). O autor de cada mensagem entra no conteúdo.
		phone = ""
		if groupName != "" {
			name = groupName + " (GRUPO)"
		} else {
			name = groupContactName(jid)
		}
	} else {
		phone = jidToPhone(jid)
		name = senderName
		if name == "" {
			name = phone
		}
	}

	contactId, sourceId, err := s.client.FindOrCreateContact(cfg.Url, cfg.AccountId, cfg.Token, cfg.InboxId, name, phone, jid, s.altIdentifiers(cfg.InstanceId, jid)...)
	if err != nil {
		return "", fmt.Errorf("falha ao criar contato %s no chatwoot: %w", jid, err)
	}

	// Inbox que já era usada (outra integração, ou instância recriada): continua na
	// conversa que o contato já tem em vez de abrir outra e separar o histórico.
	conversationId, err := s.client.LatestConversation(cfg.Url, cfg.AccountId, cfg.Token, contactId, cfg.InboxId)
	if err != nil {
		logger.LogWarn("[%s] chatwoot: não foi possível procurar conversa anterior de %s (abrindo nova): %v", cfg.InstanceId, jid, err)
	}
	if conversationId == "" {
		conversationId, err = s.client.CreateConversation(cfg.Url, cfg.AccountId, cfg.Token, cfg.InboxId, sourceId, contactId)
	} else {
		err = nil
	}
	if err != nil {
		return "", fmt.Errorf("falha ao criar conversa do contato %s no chatwoot: %w", jid, err)
	}

	mapping := &chatwoot_model.ChatwootContactMap{
		InstanceId:             cfg.InstanceId,
		Jid:                    jid,
		ChatwootContactId:      contactId,
		ChatwootConversationId: conversationId,
		InboxId:                cfg.InboxId,
	}
	if err := s.contactMapRepo.Upsert(mapping); err != nil {
		logger.LogWarn("[%s] contato/conversa criados (jid=%s) mas falha ao cachear: %v", cfg.InstanceId, jid, err)
	}

	return conversationId, nil
}

// sendTextHealing entrega o texto na conversa do contato e, se a conversa não
// existir mais (apagada pelo agente no Chatwoot), invalida o cache, recria
// contato/conversa e tenta de novo — uma vez só. Sem isso, apagar uma conversa
// no Chatwoot fazia todas as mensagens seguintes daquele contato sumirem.
func (s *chatwootService) sendTextHealing(cfg *chatwoot_model.ChatwootConfig, jid, contactName, groupName, content, messageType, sourceId string) error {
	conversationId, err := s.ensureRealContactConversation(cfg, jid, contactName, groupName)
	if err != nil {
		return err
	}

	err = s.client.SendTextMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, content, messageType, sourceId)
	if err == nil || !errors.Is(err, chatwoot_client.ErrNotFound) {
		return err
	}

	logger.LogWarn("[%s] chatwoot: conversa %s não existe mais — recriando para %s", cfg.InstanceId, conversationId, jid)
	if derr := s.contactMapRepo.DeleteByJid(cfg.InstanceId, jid); derr != nil {
		logger.LogWarn("[%s] chatwoot: falha ao invalidar cache de %s: %v", cfg.InstanceId, jid, derr)
	}

	conversationId, err = s.ensureRealContactConversation(cfg, jid, contactName, groupName)
	if err != nil {
		return err
	}
	return s.client.SendTextMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, content, messageType, sourceId)
}

// sendMediaHealing é a versão de mídia do sendTextHealing.
func (s *chatwootService) sendMediaHealing(cfg *chatwoot_model.ChatwootConfig, jid, contactName, groupName string, data []byte, filename, mimeType, caption, messageType, sourceId string) error {
	conversationId, err := s.ensureRealContactConversation(cfg, jid, contactName, groupName)
	if err != nil {
		return err
	}

	err = s.client.SendMediaMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, data, filename, mimeType, caption, messageType, sourceId)
	if err == nil || !errors.Is(err, chatwoot_client.ErrNotFound) {
		return err
	}

	logger.LogWarn("[%s] chatwoot: conversa %s não existe mais — recriando para %s", cfg.InstanceId, conversationId, jid)
	if derr := s.contactMapRepo.DeleteByJid(cfg.InstanceId, jid); derr != nil {
		logger.LogWarn("[%s] chatwoot: falha ao invalidar cache de %s: %v", cfg.InstanceId, jid, derr)
	}

	conversationId, err = s.ensureRealContactConversation(cfg, jid, contactName, groupName)
	if err != nil {
		return err
	}
	return s.client.SendMediaMessage(cfg.Url, cfg.AccountId, cfg.Token, conversationId, data, filename, mimeType, caption, messageType, sourceId)
}

// waSourceID identifica no Chatwoot a mensagem do WhatsApp que deu origem ao registro.
func waSourceID(waMsgID string) string {
	if waMsgID == "" {
		return ""
	}
	return "WAID:" + waMsgID
}

func (s *chatwootService) NotifyIncomingMessage(instanceId, jid, senderName, text, groupName, waMsgID string) error {
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || !cfg.Enabled || cfg.InboxId == "" {
		return nil
	}
	if text == "" {
		return nil
	}

	if !isChatwootContactJID(jid) {
		return nil
	}
	if isGroupJID(jid) && cfg.IgnoreGroups {
		return nil
	}

	content := text
	if isGroupJID(jid) && senderName != "" {
		// Numa conversa de grupo o contato é o grupo; identifica o autor no texto.
		content = senderName + ": " + text
	}

	if err := s.seen.do(instanceId, waMsgID, func() error {
		return s.sendTextHealing(cfg, jid, senderName, groupName, content, "incoming", waSourceID(waMsgID))
	}); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao enviar mensagem de %s: %v", instanceId, jid, err)
		return err
	}

	return nil
}

func (s *chatwootService) NotifyIncomingMedia(instanceId, jid, senderName string, data []byte, mimeType, filename, caption, groupName, waMsgID string) error {
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || !cfg.Enabled || cfg.InboxId == "" {
		return nil
	}
	if len(data) == 0 {
		return nil
	}

	if !isChatwootContactJID(jid) {
		return nil
	}
	if isGroupJID(jid) && cfg.IgnoreGroups {
		return nil
	}

	mediaCaption := caption
	if isGroupJID(jid) && senderName != "" {
		mediaCaption = strings.TrimSpace(senderName + ": " + caption)
	}

	// mimeType real (ex.: "audio/ogg") precisa ir no upload — sem ele o Chatwoot
	// classifica o anexo como "file" genérico em vez de audio/image/video.
	if err := s.seen.do(instanceId, waMsgID, func() error {
		return s.sendMediaHealing(cfg, jid, senderName, groupName, data, filename, mimeType, mediaCaption, "incoming", waSourceID(waMsgID))
	}); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao enviar mídia (%s) de %s: %v", instanceId, mimeType, jid, err)
		return err
	}

	return nil
}

// numberFromChatwootContact deriva o destino de um contato do Chatwoot que o
// evo-go ainda não conhece: prefere o identifier quando é um JID (contatos
// criados por nós guardam o JID ali), senão usa o telefone só com dígitos.
// Grupos são aceitos pelo identifier (xxx@g.us); canais/broadcast não.
func numberFromChatwootContact(identifier, phone string) string {
	if strings.Contains(identifier, "@") {
		if !isChatwootContactJID(identifier) {
			return ""
		}
		return jidFromMapping(identifier)
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	return digits
}

// jidFromMapping extrai o número (sem @domínio) do JID cacheado, pro send_service.
// LID vai inteiro: os dígitos dele não são um telefone, e sem o "@lid" o envio era
// recusado como "não tem WhatsApp".
func jidFromMapping(jid string) string {
	if strings.HasSuffix(jid, "@lid") {
		return jid
	}
	if at := strings.Index(jid, "@"); at != -1 {
		return jid[:at]
	}
	return jid
}

// outgoingAllowed centraliza as checagens comuns do espelhamento de mensagens
// enviadas (fromMe). Devolve a config quando deve espelhar, ou nil pra ignorar.
func (s *chatwootService) outgoingAllowed(instanceId, jid string) *chatwoot_model.ChatwootConfig {
	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil || !cfg.Enabled || cfg.InboxId == "" {
		return nil
	}
	if !isChatwootContactJID(jid) {
		return nil
	}
	if isGroupJID(jid) && cfg.IgnoreGroups {
		return nil
	}
	return cfg
}

// mirrorOutgoing espelha uma mensagem fromMe uma única vez. O eco do que o próprio
// agente enviou pelo Chatwoot já está lá: conta como gravado, sem enviar de novo.
func (s *chatwootService) mirrorOutgoing(instanceId, waMsgID string, send func() error) error {
	return s.seen.do(instanceId, waMsgID, func() error {
		if consumeAgentSent(waMsgID) {
			return nil
		}
		return send()
	})
}

func (s *chatwootService) NotifyOutgoingMessage(instanceId, jid, contactName, text, groupName, waMsgID string) error {
	if text == "" {
		return nil
	}
	cfg := s.outgoingAllowed(instanceId, jid)
	if cfg == nil {
		return nil
	}

	if err := s.mirrorOutgoing(instanceId, waMsgID, func() error {
		return s.sendTextHealing(cfg, jid, contactName, groupName, text, "outgoing", waSourceID(waMsgID))
	}); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao espelhar mensagem enviada para %s: %v", instanceId, jid, err)
		return err
	}

	return nil
}

func (s *chatwootService) NotifyOutgoingMedia(instanceId, jid, contactName string, data []byte, mimeType, filename, caption, groupName, waMsgID string) error {
	if len(data) == 0 {
		return nil
	}
	cfg := s.outgoingAllowed(instanceId, jid)
	if cfg == nil {
		return nil
	}

	if err := s.mirrorOutgoing(instanceId, waMsgID, func() error {
		return s.sendMediaHealing(cfg, jid, contactName, groupName, data, filename, mimeType, caption, "outgoing", waSourceID(waMsgID))
	}); err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao espelhar mídia enviada para %s: %v", instanceId, jid, err)
		return err
	}

	return nil
}

func (s *chatwootService) HandleAgentReply(instanceId, chatwootConversationId string, reply AgentReplyStruct) error {
	if s.sender == nil {
		return nil
	}
	if reply.Content == "" && len(reply.Attachments) == 0 {
		return nil
	}

	cfg, err := s.repo.GetByInstanceId(instanceId)
	if err != nil {
		return nil
	}

	// Conversa de status (QR/conexão) não é contato real — nunca vira envio.
	if cfg.QrConversationId != "" && cfg.QrConversationId == chatwootConversationId {
		return nil
	}

	instance, err := s.instanceRepo.GetInstanceByID(instanceId)
	if err != nil {
		return fmt.Errorf("instância não encontrada: %w", err)
	}

	// Conversa criada pelo evo-go já está no cache. Conversa aberta pelo AGENTE
	// no Chatwoot (contato salvo lá e "nova conversa") não está — antes era
	// descartada em silêncio. Nesse caso o destino vem do contato que o próprio
	// webhook traz (conversation.meta.sender), e o mapeamento é gravado depois do
	// envio pra resposta do contato cair nessa mesma conversa.
	var number string
	mapping, mapErr := s.contactMapRepo.GetByConversationId(instanceId, chatwootConversationId)
	if mapErr == nil {
		number = jidFromMapping(mapping.Jid)
	} else {
		number = numberFromChatwootContact(reply.ContactIdentifier, reply.ContactPhone)
		if number == "" || reply.ContactPhone == statusContactPhone(cfg.InboxId) {
			// Sem telefone/identifier utilizável (ou é o contato sintético de status).
			return nil
		}
		logger.LogInfo("[%s] chatwoot: conversa %s aberta no Chatwoot, sem mapeamento — enviando para %s", instanceId, chatwootConversationId, number)
	}

	// Depois do envio: grava/atualiza o mapeamento dessa conversa com o JID que o
	// WhatsApp resolveu (com ou sem 9º dígito), casando com o JID das mensagens
	// que o contato mandar de volta.
	remember := func(chatJID string) {
		if mapErr == nil || chatJID == "" {
			return
		}
		m := &chatwoot_model.ChatwootContactMap{
			InstanceId:             instanceId,
			Jid:                    chatJID,
			ChatwootContactId:      reply.ContactId,
			ChatwootConversationId: chatwootConversationId,
			InboxId:                cfg.InboxId,
		}
		if err := s.contactMapRepo.Upsert(m); err != nil {
			logger.LogWarn("[%s] chatwoot: envio ok mas falha ao mapear conversa %s -> %s: %v", instanceId, chatwootConversationId, chatJID, err)
		}
	}

	content := reply.Content
	if cfg.SignMsg && reply.SenderName != "" && content != "" {
		content = fmt.Sprintf("*%s:*\n%s", reply.SenderName, content)
	}

	if len(reply.Options) > 0 && reply.Content != "" && len(reply.Attachments) == 0 {
		// Menu automático: vai sem a assinatura do agente.
		content = optionsAsText(reply.Content, reply.Options)
		if len(reply.Options) <= maxListOptions {
			waMsgID, jid, sendErr := s.sender.SendOptions(number, reply.Content, reply.Options, instance)
			if sendErr == nil {
				markAgentSent(waMsgID)
				remember(jid)
				s.trackMessage(cfg, chatwootConversationId, reply.MessageId, waMsgID)
				return nil
			}
			logger.LogWarn("[%s] chatwoot: opções clicáveis recusadas, enviando o menu em texto: %v", instanceId, sendErr)
		}
	}

	waMsgIDs, chatJID, err := s.sendAgentReply(number, content, reply.Attachments, instance)
	remember(chatJID)
	if err != nil {
		logger.LogWarn("[%s] chatwoot: falha ao reenviar resposta do agente pro WhatsApp (numero=%s): %v", instanceId, number, err)
		// Sem vínculo de recibo aqui: um "entregue" da parte que saiu apagaria o aviso
		// de falha.
		s.markFailed(cfg, chatwootConversationId, reply.MessageId, err)
		return err
	}
	for _, waMsgID := range waMsgIDs {
		s.trackMessage(cfg, chatwootConversationId, reply.MessageId, waMsgID)
	}

	logger.LogInfo("[%s] chatwoot: resposta do agente reenviada pro WhatsApp (jid=%s, partes=%d)", instanceId, chatJID, len(waMsgIDs))
	return nil
}

// sendAgentReply envia o texto e TODOS os anexos da resposta. O texto vai como
// legenda do primeiro anexo; áudio não tem legenda no WhatsApp, então nesse caso o
// texto sai antes, em mensagem própria. Um anexo com erro não impede os demais.
func (s *chatwootService) sendAgentReply(number, content string, attachments []AgentReplyAttachment, instance *instance_model.Instance) (waMsgIDs []string, chatJID string, err error) {
	var errs []error
	sent := func(waMsgID, jid string, sendErr error) {
		if sendErr != nil {
			errs = append(errs, sendErr)
			return
		}
		// Marca pra ignorar o eco fromMe desse envio (já está no Chatwoot).
		markAgentSent(waMsgID)
		waMsgIDs = append(waMsgIDs, waMsgID)
		if jid != "" {
			chatJID = jid
		}
	}

	if content != "" && (len(attachments) == 0 || attachments[0].FileType == "audio") {
		sent(s.sender.SendText(number, content, instance))
		content = ""
	}
	for i, attachment := range attachments {
		data, mediaType, filename, downloadErr := s.download(attachment)
		if downloadErr != nil {
			errs = append(errs, fmt.Errorf("falha ao baixar o anexo %d: %w", i+1, downloadErr))
			continue
		}
		sent(s.sender.SendMedia(number, data, mediaType, filename, content, instance))
		content = "" // legenda só no primeiro que sair
	}
	if content != "" {
		// O anexo que levaria a legenda não pôde ser baixado: não perde o texto.
		sent(s.sender.SendText(number, content, instance))
	}
	return waMsgIDs, chatJID, errors.Join(errs...)
}

// downloadChatwootAttachment baixa o anexo que o agente enviou no Chatwoot (a
// data_url é pública, sem precisar de api_access_token) e traduz o file_type
// do Chatwoot pro "Type" que o send_service espera.
func downloadChatwootAttachment(attachment AgentReplyAttachment) (data []byte, mediaType, filename string, err error) {
	resp, err := safefetch.Get(attachment.DataUrl)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("chatwoot retornou %d ao baixar anexo", resp.StatusCode)
	}

	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", "", err
	}

	switch attachment.FileType {
	case "image":
		mediaType = "image"
	case "video":
		mediaType = "video"
	case "audio":
		mediaType = "audio"
	default:
		mediaType = "document"
	}

	filename = path.Base(attachment.DataUrl)
	if filename == "" || filename == "." || filename == "/" {
		filename = "arquivo"
	}

	return data, mediaType, filename, nil
}

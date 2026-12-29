package chatwoot_client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	neturl "net/url"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound marca respostas 404 do Chatwoot ("Resource could not be found").
// Serve pra distinguir "o recurso sumiu" (conversa apagada pelo agente, inbox
// deletada) de um erro qualquer — nesses casos dá pra recriar em vez de desistir.
var ErrNotFound = errors.New("chatwoot: recurso não encontrado")

// Client fala com a API administrativa do Chatwoot (criação de inbox, etc).
// Não confundir com o webhook do Chatwoot (esse é recebido, não chamado por aqui).
type Client struct {
	httpClient *http.Client
	// Anexo grande demora mais que uma chamada comum. Desistir cedo repete o envio de
	// algo que o Chatwoot já estava gravando, e a mensagem aparece duplicada.
	uploadClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient:   &http.Client{Timeout: 15 * time.Second},
		uploadClient: &http.Client{Timeout: 2 * time.Minute},
	}
}

// CreateInbox cria uma inbox do tipo "API Channel" na conta informada, usada pra
// receber/enviar mensagens da instância WhatsApp via API própria (sem canal oficial
// da Meta). Retorna o InboxId criado.
// Doc: POST /api/v1/accounts/{account_id}/inboxes (Channel::Api)
func (c *Client) CreateInbox(baseURL, accountId, token, inboxName, webhookURL string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/inboxes", strings.TrimRight(baseURL, "/"), accountId)

	channel := map[string]any{
		"type": "api",
	}
	// webhook_url na inbox tipo "api" faz o Chatwoot mandar as respostas do agente
	// de volta pro Evolution GO automaticamente (two-way sem config manual).
	if webhookURL != "" {
		channel["webhook_url"] = webhookURL
	}

	respBody, err := c.doJSON(http.MethodPost, url, token, map[string]any{
		"name":    inboxName,
		"channel": channel,
	})
	if err != nil {
		return "", err
	}

	var parsed struct {
		Id int `json:"id"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("resposta inesperada do chatwoot: %w", err)
	}

	return fmt.Sprintf("%d", parsed.Id), nil
}

// InboxTypeAPI é o único tipo de inbox que esta integração consegue usar.
const InboxTypeAPI = "Channel::Api"

// InboxType devolve o tipo do canal da inbox ("Channel::Api", "Channel::Email"...)
// ou ErrNotFound se ela não existe. Em falha de rede/outros status devolve outro
// erro — nesse caso o chamador NÃO deve assumir que a inbox sumiu.
// Doc: GET /api/v1/accounts/{account_id}/inboxes/{inbox_id}
func (c *Client) InboxType(baseURL, accountId, token, inboxId string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/inboxes/%s", strings.TrimRight(baseURL, "/"), accountId, neturl.PathEscape(inboxId))
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("api_access_token", token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK:
		var inbox struct {
			ChannelType string `json:"channel_type"`
		}
		if err := json.Unmarshal(body, &inbox); err != nil {
			return "", fmt.Errorf("resposta inesperada do chatwoot ao ler inbox: %w", err)
		}
		return inbox.ChannelType, nil
	case http.StatusNotFound:
		return "", ErrNotFound
	default:
		return "", fmt.Errorf("chatwoot retornou %d ao verificar inbox %s: %s", resp.StatusCode, inboxId, string(body))
	}
}

// LatestConversation devolve a conversa mais recente do contato nessa inbox, ou ""
// se não houver. Mantém o histórico numa conversa só quando a inbox já era usada
// por outra integração.
// Doc: GET /api/v1/accounts/{account_id}/contacts/{contact_id}/conversations
func (c *Client) LatestConversation(baseURL, accountId, token, contactId, inboxId string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/contacts/%s/conversations", strings.TrimRight(baseURL, "/"), accountId, contactId)
	respBody, err := c.doJSON(http.MethodGet, url, token, nil)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Payload []struct {
			Id             int   `json:"id"`
			InboxId        int   `json:"inbox_id"`
			LastActivityAt int64 `json:"last_activity_at"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("resposta inesperada do chatwoot ao listar conversas do contato: %w", err)
	}
	latest, latestAt := "", int64(-1)
	for _, conv := range parsed.Payload {
		if strconv.Itoa(conv.InboxId) == inboxId && conv.LastActivityAt > latestAt {
			latest, latestAt = strconv.Itoa(conv.Id), conv.LastActivityAt
		}
	}
	return latest, nil
}

// UpdateMessageStatus muda o status da mensagem (delivered/read/failed).
// externalError é o motivo mostrado ao agente quando failed. O Chatwoot só aceita
// em inbox do tipo API.
// Doc: PATCH /api/v1/accounts/{account_id}/conversations/{conversation_id}/messages/{id}
func (c *Client) UpdateMessageStatus(baseURL, accountId, token, conversationId, messageId, status, externalError string) error {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/conversations/%s/messages/%s", strings.TrimRight(baseURL, "/"), accountId, conversationId, messageId)
	body := map[string]any{"status": status}
	if externalError != "" {
		body["external_error"] = externalError
	}
	_, err := c.doJSON(http.MethodPatch, url, token, body)
	return err
}

// ConversationAssignee devolve o agente atribuído à conversa (0 = nenhum) e o
// status dela (open/resolved/pending/snoozed).
// Doc: GET /api/v1/accounts/{account_id}/conversations/{conversation_id}
func (c *Client) ConversationAssignee(baseURL, accountId, token, conversationId string) (int, string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/conversations/%s", strings.TrimRight(baseURL, "/"), accountId, conversationId)
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("api_access_token", token)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusNotFound {
		return 0, "", ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("chatwoot retornou %d ao ler conversa %s", resp.StatusCode, conversationId)
	}
	var conv struct {
		Status string `json:"status"`
		Meta   struct {
			Assignee *struct {
				Id int `json:"id"`
			} `json:"assignee"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(body, &conv); err != nil {
		return 0, "", err
	}
	if conv.Meta.Assignee == nil {
		return 0, conv.Status, nil
	}
	return conv.Meta.Assignee.Id, conv.Status, nil
}

// UpdateInboxWebhook aponta o webhook de uma inbox JÁ EXISTENTE de volta pro
// Evolution GO. O webhook_url só é aplicado na criação da inbox, então uma inbox
// antiga (ou recriada à mão no Chatwoot) ficaria sem o caminho de volta e a
// resposta do agente nunca sairia pro WhatsApp. Idempotente.
// Doc: PATCH /api/v1/accounts/{account_id}/inboxes/{inbox_id}
func (c *Client) UpdateInboxWebhook(baseURL, accountId, token, inboxId, webhookURL string) error {
	if inboxId == "" || webhookURL == "" {
		return nil
	}
	url := fmt.Sprintf("%s/api/v1/accounts/%s/inboxes/%s", strings.TrimRight(baseURL, "/"), accountId, inboxId)
	_, err := c.doJSON(http.MethodPatch, url, token, map[string]any{
		"channel": map[string]any{"webhook_url": webhookURL},
	})
	return err
}

// retryDelays define o backoff entre tentativas — falha de rede/instabilidade
// pontual do Chatwoot não pode virar mensagem perdida silenciosamente.
var retryDelays = []time.Duration{500 * time.Millisecond, 2 * time.Second}

// isRetryableStatus decide se vale tentar de novo: falha de rede (sem status)
// e 5xx são transitórios; 4xx é erro de validação real (ex.: telefone
// inválido) — repetir não muda o resultado.
func isRetryableStatus(statusCode int) bool {
	return statusCode == 0 || statusCode >= 500
}

func (c *Client) doJSON(method, url, token string, body map[string]any) ([]byte, error) {
	var encoded []byte
	if body != nil {
		var err error
		encoded, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}

	var lastErr error
	for attempt := 0; attempt <= len(retryDelays); attempt++ {
		if attempt > 0 {
			time.Sleep(retryDelays[attempt-1])
		}

		var reader io.Reader
		if encoded != nil {
			reader = bytes.NewReader(encoded)
		}

		req, err := http.NewRequest(method, url, reader)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("api_access_token", token)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("chatwoot retornou %d: %s", resp.StatusCode, string(respBody))
			if resp.StatusCode == http.StatusNotFound {
				// Recurso sumiu (ex.: conversa apagada) — sinaliza pro chamador poder recriar.
				return nil, fmt.Errorf("%w: %s", ErrNotFound, string(respBody))
			}
			if !isRetryableStatus(resp.StatusCode) {
				return nil, lastErr
			}
			continue
		}

		return respBody, nil
	}

	return nil, fmt.Errorf("falha após %d tentativas: %w", len(retryDelays)+1, lastErr)
}

// FindOrCreateContact garante que existe um contato vinculado à inbox
// (contact_inbox), criando-o se necessário. Retorna o contactId e o sourceId (identidade
// do contato dentro do canal da inbox, usado pra abrir a conversa).
//
// Procura antes de criar: o contato pode já existir com o celular brasileiro escrito
// com ou sem o nono dígito, ou guardado só pelo identifier (JID) ou por um dos
// altIdentifiers (LID). Criar direto abriria um segundo contato e separaria o histórico.
// Doc: POST /api/v1/accounts/{account_id}/contacts
func (c *Client) FindOrCreateContact(baseURL, accountId, token, inboxId, name, phoneNumber, identifier string, altIdentifiers ...string) (contactId string, sourceId string, err error) {
	contactId, sourceId, searchErr := c.searchContact(baseURL, accountId, token, inboxId, phoneNumber, append([]string{identifier}, altIdentifiers...))
	if contactId != "" {
		if sourceId == "" {
			sourceId, err = c.EnsureContactInbox(baseURL, accountId, token, contactId, inboxId)
			if err != nil {
				return "", "", err
			}
		}
		return contactId, sourceId, nil
	}

	url := fmt.Sprintf("%s/api/v1/accounts/%s/contacts", strings.TrimRight(baseURL, "/"), accountId)

	inboxIdInt, _ := strconv.Atoi(inboxId)
	body := map[string]any{
		"inbox_id":   inboxIdInt,
		"name":       name,
		"identifier": identifier,
	}
	// Grupo não tem telefone: mandar "phone_number": "" faz o Chatwoot recusar o
	// contato. Só envia o campo quando há telefone de verdade (1:1).
	if phoneNumber != "" {
		body["phone_number"] = phoneNumber
	}

	respBody, err := c.doJSON(http.MethodPost, url, token, body)
	if err != nil {
		// Se a busca também falhou, os dois motivos ajudam a entender.
		return "", "", errors.Join(err, searchErr)
	}

	var parsed struct {
		Payload struct {
			Contact struct {
				Id int `json:"id"`
			} `json:"contact"`
			ContactInbox struct {
				SourceId string `json:"source_id"`
			} `json:"contact_inbox"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", "", fmt.Errorf("resposta inesperada do chatwoot ao criar contato: %w", err)
	}

	return fmt.Sprintf("%d", parsed.Payload.Contact.Id), parsed.Payload.ContactInbox.SourceId, nil
}

// searchContact acha um contato já existente na conta. Tenta, nesta ordem, o telefone,
// o mesmo celular com/sem o nono dígito e os identifiers. Quem já está vinculado à
// inbox atual tem preferência (é onde está o histórico); sem nenhum vinculado, devolve
// o primeiro achado com sourceId vazio e o chamador cria o vínculo.
// contactId vazio = não existe, ou a busca falhou (err diz o motivo).
func (c *Client) searchContact(baseURL, accountId, token, inboxId, phoneNumber string, identifiers []string) (contactId string, sourceId string, err error) {
	type contact struct {
		Id             int    `json:"id"`
		PhoneNumber    string `json:"phone_number"`
		Identifier     string `json:"identifier"`
		ContactInboxes []struct {
			SourceId string `json:"source_id"`
			Inbox    struct {
				Id int `json:"id"`
			} `json:"inbox"`
		} `json:"contact_inboxes"`
	}

	// A busca do chatwoot é fuzzy (nome/email/telefone parcial) — sem conferir o valor
	// exato, um resultado qualquer do texto pesquisado podia ser aceito como se fosse o
	// contato certo (já aconteceu com as mensagens de status).
	try := func(query string, match func(contact) bool) (found bool) {
		if query == "" {
			return false
		}
		url := fmt.Sprintf("%s/api/v1/accounts/%s/contacts/search?q=%s", strings.TrimRight(baseURL, "/"), accountId, neturl.QueryEscape(query))
		respBody, reqErr := c.doJSON(http.MethodGet, url, token, nil)
		if reqErr != nil {
			err = fmt.Errorf("falha ao buscar contato no chatwoot: %w", reqErr)
			return false
		}
		var parsed struct {
			Payload []contact `json:"payload"`
		}
		if jsonErr := json.Unmarshal(respBody, &parsed); jsonErr != nil {
			err = fmt.Errorf("resposta inesperada do chatwoot ao buscar contato: %w", jsonErr)
			return false
		}
		for _, ct := range parsed.Payload {
			if !match(ct) {
				continue
			}
			for _, ci := range ct.ContactInboxes {
				if strconv.Itoa(ci.Inbox.Id) == inboxId {
					contactId, sourceId = strconv.Itoa(ct.Id), ci.SourceId
					return true
				}
			}
			if contactId == "" {
				contactId = strconv.Itoa(ct.Id)
			}
		}
		return false
	}

	for _, phone := range []string{phoneNumber, otherBrazilMobile(phoneNumber)} {
		if try(phone, func(ct contact) bool { return ct.PhoneNumber == phone }) {
			return contactId, sourceId, nil
		}
	}
	for _, identifier := range identifiers {
		if try(identifier, func(ct contact) bool { return ct.Identifier == identifier }) {
			return contactId, sourceId, nil
		}
	}
	return contactId, "", err
}

// otherBrazilMobile devolve o mesmo celular brasileiro na outra grafia: sem o nono
// dígito quando ele está presente, com ele quando falta. O WhatsApp usa as duas,
// conforme a idade da conta. "" quando não é celular do Brasil.
func otherBrazilMobile(phone string) string {
	if !strings.HasPrefix(phone, "+55") {
		return ""
	}
	switch {
	case len(phone) == 14 && phone[5] == '9' && phone[6] >= '6': // +55 DD 9XXXXXXXX
		return phone[:5] + phone[6:]
	case len(phone) == 13 && phone[5] >= '6': // +55 DD XXXXXXXX (fixo começa com 2 a 5)
		return phone[:5] + "9" + phone[5:]
	}
	return ""
}

// EnsureContactInbox vincula um contato já existente à inbox informada e devolve
// o source_id desse vínculo — necessário pra abrir conversa nessa inbox. É o que
// permite reaproveitar contatos antigos quando a inbox é recriada.
// Doc: POST /api/v1/accounts/{account_id}/contacts/{contact_id}/contact_inboxes
func (c *Client) EnsureContactInbox(baseURL, accountId, token, contactId, inboxId string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/contacts/%s/contact_inboxes", strings.TrimRight(baseURL, "/"), accountId, contactId)

	inboxIdInt, _ := strconv.Atoi(inboxId)
	respBody, err := c.doJSON(http.MethodPost, url, token, map[string]any{"inbox_id": inboxIdInt})
	if err != nil {
		return "", fmt.Errorf("falha ao vincular contato %s à inbox %s: %w", contactId, inboxId, err)
	}

	// A resposta traz o contact_inbox criado (source_id no topo ou sob payload).
	var parsed struct {
		SourceId string `json:"source_id"`
		Payload  struct {
			SourceId string `json:"source_id"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("resposta inesperada do chatwoot ao vincular contato à inbox: %w", err)
	}
	if parsed.SourceId != "" {
		return parsed.SourceId, nil
	}
	if parsed.Payload.SourceId != "" {
		return parsed.Payload.SourceId, nil
	}
	return "", fmt.Errorf("chatwoot não devolveu source_id ao vincular contato %s à inbox %s", contactId, inboxId)
}

// CreateConversation abre uma conversa nova pro contato dentro da inbox.
// Doc: POST /api/v1/accounts/{account_id}/conversations
func (c *Client) CreateConversation(baseURL, accountId, token, inboxId, sourceId, contactId string) (string, error) {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/conversations", strings.TrimRight(baseURL, "/"), accountId)

	inboxIdInt, _ := strconv.Atoi(inboxId)
	contactIdInt, _ := strconv.Atoi(contactId)
	body := map[string]any{
		"source_id":  sourceId,
		"inbox_id":   inboxIdInt,
		"contact_id": contactIdInt,
		"status":     "open",
	}

	respBody, err := c.doJSON(http.MethodPost, url, token, body)
	if err != nil {
		return "", err
	}

	var parsed struct {
		Id int `json:"id"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", fmt.Errorf("resposta inesperada do chatwoot ao criar conversa: %w", err)
	}

	return fmt.Sprintf("%d", parsed.Id), nil
}

// SendTextMessage posta uma mensagem de texto numa conversa existente.
// messageType é "outgoing" (nosso sistema/agente falando) ou "incoming"
// (mensagem real vinda do contato do WhatsApp) — Chatwoot exibe e conta
// não-lidas de forma diferente pra cada um.
// Doc: POST /api/v1/accounts/{account_id}/conversations/{conversation_id}/messages
// sourceId, quando preenchido, marca a mensagem na origem (usamos "WAID:<id da
// mensagem no WhatsApp>"). Serve pra quebrar loop: o webhook do Chatwoot ignora
// mensagens que já vieram do WhatsApp, evitando reenviar de volta pro contato.
func (c *Client) SendTextMessage(baseURL, accountId, token, conversationId, content, messageType, sourceId string) error {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/conversations/%s/messages", strings.TrimRight(baseURL, "/"), accountId, conversationId)

	body := map[string]any{
		"content":      content,
		"message_type": messageType,
		"private":      false,
	}
	if sourceId != "" {
		body["source_id"] = sourceId
	}

	_, err := c.doJSON(http.MethodPost, url, token, body)
	return err
}

// SendMediaMessage posta um arquivo (imagem, áudio, vídeo, documento) como anexo
// numa conversa existente, com legenda opcional. messageType é "incoming"
// (mídia real vinda do WhatsApp) ou "outgoing" (QR code, avisos de sistema).
func (c *Client) SendMediaMessage(baseURL, accountId, token, conversationId string, mediaBytes []byte, filename, mimeType, caption, messageType, sourceId string) error {
	url := fmt.Sprintf("%s/api/v1/accounts/%s/conversations/%s/messages", strings.TrimRight(baseURL, "/"), accountId, conversationId)

	buildRequest := func() (*http.Request, error) {
		var buf bytes.Buffer
		writer := multipart.NewWriter(&buf)

		if err := writer.WriteField("content", caption); err != nil {
			return nil, err
		}
		if err := writer.WriteField("message_type", messageType); err != nil {
			return nil, err
		}
		// Mesmo marcador anti-loop do SendTextMessage (ver comentário lá).
		if sourceId != "" {
			if err := writer.WriteField("source_id", sourceId); err != nil {
				return nil, err
			}
		}

		// CreateFormFile sempre manda "application/octet-stream" — sem o
		// Content-Type real (audio/ogg, video/mp4 etc), o Chatwoot classifica o
		// anexo como "file" genérico em vez de renderizar o player de
		// áudio/vídeo/imagem certo. Por isso monta a parte manualmente.
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="attachments[]"; filename="%s"`, filename))
		if mimeType != "" {
			header.Set("Content-Type", mimeType)
		}
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(mediaBytes); err != nil {
			return nil, err
		}
		if err := writer.Close(); err != nil {
			return nil, err
		}

		req, err := http.NewRequest(http.MethodPost, url, &buf)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("api_access_token", token)
		return req, nil
	}

	var lastErr error
	for attempt := 0; attempt <= len(retryDelays); attempt++ {
		if attempt > 0 {
			time.Sleep(retryDelays[attempt-1])
		}

		req, err := buildRequest()
		if err != nil {
			return err
		}

		resp, err := c.uploadClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("chatwoot retornou %d ao enviar mídia: %s", resp.StatusCode, string(respBody))
			if resp.StatusCode == http.StatusNotFound {
				return fmt.Errorf("%w: %s", ErrNotFound, string(respBody))
			}
			if !isRetryableStatus(resp.StatusCode) {
				return lastErr
			}
			continue
		}

		return nil
	}

	return fmt.Errorf("falha após %d tentativas: %w", len(retryDelays)+1, lastErr)
}

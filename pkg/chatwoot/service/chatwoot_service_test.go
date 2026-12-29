package chatwoot_service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	chatwoot_model "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/model"
	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
	instance_repository "github.com/EvolutionAPI/evolution-go/pkg/instance/repository"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"gorm.io/gorm"
)

type fakeConfigRepo struct {
	cfg       *chatwoot_model.ChatwootConfig
	qrCleared bool
}

func (r *fakeConfigRepo) GetByInstanceId(string) (*chatwoot_model.ChatwootConfig, error) {
	if r.cfg == nil {
		return nil, gorm.ErrRecordNotFound
	}
	c := *r.cfg
	return &c, nil
}
func (r *fakeConfigRepo) Upsert(c *chatwoot_model.ChatwootConfig) error {
	v := *c
	r.cfg = &v
	return nil
}
func (r *fakeConfigRepo) Delete(string) error              { r.cfg = nil; return nil }
func (r *fakeConfigRepo) ClearQrConversation(string) error { r.qrCleared = true; return nil }

type fakeContactRepo struct {
	mu   sync.Mutex
	rows map[string]*chatwoot_model.ChatwootContactMap
}

func (r *fakeContactRepo) GetByJid(_, jid string) (*chatwoot_model.ChatwootContactMap, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if m := r.rows[jid]; m != nil {
		return m, nil
	}
	return nil, gorm.ErrRecordNotFound
}
func (r *fakeContactRepo) GetByConversationId(_, id string) (*chatwoot_model.ChatwootContactMap, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.rows {
		if m.ChatwootConversationId == id {
			return m, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}
func (r *fakeContactRepo) Upsert(m *chatwoot_model.ChatwootContactMap) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[m.Jid] = m
	return nil
}
func (r *fakeContactRepo) DeleteByJid(_, jid string) error { delete(r.rows, jid); return nil }

type fakeMessageRepo struct {
	mu   sync.Mutex
	rows map[string]*chatwoot_model.ChatwootMessageMap
}

func (r *fakeMessageRepo) Save(m *chatwoot_model.ChatwootMessageMap) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rows[m.WaMessageId] = m
	return nil
}
func (r *fakeMessageRepo) Advance(_ string, ids []string, rank int) (out []chatwoot_model.ChatwootMessageMap, _ error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, id := range ids {
		if m := r.rows[id]; m != nil && m.StatusRank < rank {
			m.StatusRank = rank
			out = append(out, *m)
		}
	}
	return out, nil
}
func (r *fakeMessageRepo) DeleteOlderThan(time.Time) error { return nil }

type fakeInstanceRepo struct {
	instance_repository.InstanceRepository
}

func (fakeInstanceRepo) GetInstanceByID(id string) (*instance_model.Instance, error) {
	return &instance_model.Instance{Id: id}, nil
}

type fakeSender struct {
	log     []string
	failOn  string
	onSend  func(waID string)
	counter int
}

func (s *fakeSender) send(entry string) (string, string, error) {
	if s.failOn != "" && strings.Contains(entry, s.failOn) {
		return "", "", errors.New("sem WhatsApp")
	}
	s.counter++
	id := fmt.Sprintf("WA%d", s.counter)
	s.log = append(s.log, entry)
	if s.onSend != nil {
		s.onSend(id)
	}
	return id, "5511@s.whatsapp.net", nil
}
func (s *fakeSender) SendText(_, text string, _ *instance_model.Instance) (string, string, error) {
	return s.send("text:" + text)
}
func (s *fakeSender) SendMedia(_ string, _ []byte, mediaType, filename, caption string, _ *instance_model.Instance) (string, string, error) {
	return s.send(mediaType + ":" + filename + ":" + caption)
}

func (s *fakeSender) SendOptions(_, text string, options []ReplyOption, _ *instance_model.Instance) (string, string, error) {
	return s.send(fmt.Sprintf("options:%s:%v", text, options))
}

type call struct {
	method, path string
	body         map[string]any
}

// newTestService sobe um Chatwoot falso; routes mapeia "MÉTODO /caminho" para o JSON
// de resposta. Rota ausente devolve 404.
func newTestService(t *testing.T, routes map[string]string) (*chatwootService, *fakeConfigRepo, *fakeSender, func() []call, string) {
	t.Helper()
	var mu sync.Mutex
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		c := call{method: r.Method, path: strings.TrimPrefix(r.URL.Path, "/api/v1/accounts/1")}
		_ = json.Unmarshal(raw, &c.body)
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		if resp, ok := routes[c.method+" "+c.path]; ok {
			_, _ = io.WriteString(w, resp)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	repo := &fakeConfigRepo{}
	sender := &fakeSender{}
	s := NewChatwootService(repo,
		&fakeContactRepo{rows: map[string]*chatwoot_model.ChatwootContactMap{}},
		&fakeMessageRepo{rows: map[string]*chatwoot_model.ChatwootMessageMap{}},
		fakeInstanceRepo{}, "https://evo.example.com", "s3gr&do").(*chatwootService)
	s.SetSender(sender)
	s.download = func(a AgentReplyAttachment) ([]byte, string, string, error) {
		if a.DataUrl == "bad" {
			return nil, "", "", errors.New("404")
		}
		return []byte("x"), a.FileType, a.DataUrl, nil
	}
	return s, repo, sender, func() []call {
		mu.Lock()
		defer mu.Unlock()
		return append([]call(nil), calls...)
	}, srv.URL
}

func savedConfig(url, inbox string) *chatwoot_model.ChatwootConfig {
	return &chatwoot_model.ChatwootConfig{InstanceId: "i1", Enabled: true, Url: url, AccountId: "1", Token: "t", InboxId: inbox}
}

func input(url, inbox string, autoCreate bool) SetConfigStruct {
	return SetConfigStruct{Enabled: true, Url: url, AccountId: "1", Token: "t", InboxId: inbox, AutoCreate: autoCreate}
}

func TestSetConfigExistingInbox(t *testing.T) {
	const api = `{"channel_type":"Channel::Api"}`
	cases := []struct {
		name, saved, chosen string
		autoCreate          bool
		routes              map[string]string
		wantInbox, wantErr  string
		wantCreate          bool
	}{
		{"usa a inbox informada sem criar outra", "", "42", false, map[string]string{"GET /inboxes/42": api, "PATCH /inboxes/42": "{}"}, "42", "", false},
		{"informada tem prioridade sobre AutoCreate", "", "42", true, map[string]string{"GET /inboxes/42": api, "PATCH /inboxes/42": "{}"}, "42", "", false},
		{"troca a inbox salva", "7", "42", true, map[string]string{"GET /inboxes/42": api, "PATCH /inboxes/42": "{}"}, "42", "", false},
		{"recusa inbox inexistente", "7", "99", true, nil, "7", "não existe", false},
		{"recusa inbox de outro tipo", "7", "42", true, map[string]string{"GET /inboxes/42": `{"channel_type":"Channel::Email"}`}, "7", "tipo API", false},
		{"cria quando não há nenhuma", "", "", true, map[string]string{"POST /inboxes": `{"id":50}`, "PATCH /inboxes/50": "{}"}, "50", "", true},
		{"recria a salva que foi apagada", "7", "7", true, map[string]string{"POST /inboxes": `{"id":50}`, "PATCH /inboxes/50": "{}"}, "50", "", true},
		{"campo vazio mantém a salva", "7", "", true, map[string]string{"GET /inboxes/7": api, "PATCH /inboxes/7": "{}"}, "7", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, repo, _, calls, url := newTestService(t, c.routes)
			if c.saved != "" {
				repo.cfg = savedConfig(url, c.saved)
			}
			_, warning, err := s.SetConfig("i1", input(url, c.chosen, c.autoCreate), "")
			if (err != nil) != (c.wantErr != "") || (err != nil && !strings.Contains(err.Error(), c.wantErr)) {
				t.Fatalf("erro = %v, esperado %q", err, c.wantErr)
			}
			if warning != "" {
				t.Fatalf("aviso inesperado: %s", warning)
			}
			if repo.cfg.InboxId != c.wantInbox {
				t.Fatalf("inbox = %q, esperado %q", repo.cfg.InboxId, c.wantInbox)
			}
			if want := c.saved != "" && c.saved != c.wantInbox; repo.qrCleared != want {
				t.Fatalf("conversa de status limpa = %v, esperado %v", repo.qrCleared, want)
			}
			created := false
			for _, call := range calls() {
				created = created || (call.method == "POST" && call.path == "/inboxes")
				if call.method == "PATCH" {
					hook, _ := call.body["channel"].(map[string]any)
					if got := hook["webhook_url"]; got != "https://evo.example.com/instance/chatwoot/webhook/i1?token=s3gr%26do" {
						t.Fatalf("webhook_url = %v", got)
					}
				}
			}
			if created != c.wantCreate {
				t.Fatalf("criou inbox = %v", created)
			}
		})
	}
}

func TestAgentReplyWithOptions(t *testing.T) {
	two := []ReplyOption{{"Admissão", "1"}, {"Férias", "2"}}
	cases := []struct {
		name, failOn string
		options      []ReplyOption
		want         string
	}{
		{"clicável, sem assinatura", "", two, "options:Escolha:[{Admissão 1} {Férias 2}]"},
		{"recusado vira texto", "options:", two, "text:Escolha\n\n*1* - Admissão\n*2* - Férias"},
		{"acima do limite vira texto", "", make([]ReplyOption, maxListOptions+1), "text:Escolha\n\n*1* - "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, repo, sender, _, url := newTestService(t, map[string]string{"PATCH /conversations/9/messages/77": "{}"})
			repo.cfg = savedConfig(url, "42")
			repo.cfg.SignMsg = true
			sender.failOn = c.failOn
			if err := s.HandleAgentReply("i1", "9", AgentReplyStruct{MessageId: "77", Content: "Escolha", SenderName: "Bot", ContactPhone: "+5511", Options: c.options}); err != nil {
				t.Fatal(err)
			}
			if len(sender.log) != 1 || !strings.HasPrefix(sender.log[0], c.want) {
				t.Fatalf("enviado %q, esperado %q", sender.log, c.want)
			}
		})
	}
}

func TestAgentReplySendsEveryAttachment(t *testing.T) {
	img, pdf, audio, bad := AgentReplyAttachment{"a.png", "image"}, AgentReplyAttachment{"b.pdf", "document"}, AgentReplyAttachment{"c.ogg", "audio"}, AgentReplyAttachment{"bad", "image"}
	cases := []struct {
		name  string
		files []AgentReplyAttachment
		want  string
		fails bool
	}{
		{"só texto", nil, "text:oi", false},
		{"dois anexos, legenda no primeiro", []AgentReplyAttachment{img, pdf}, "image:a.png:oi|document:b.pdf:", false},
		{"áudio não leva legenda", []AgentReplyAttachment{audio, img}, "text:oi|audio:c.ogg:|image:a.png:", false},
		{"anexo com erro não impede o próximo", []AgentReplyAttachment{bad, pdf}, "document:b.pdf:oi", true},
		{"anexo com erro não perde o texto", []AgentReplyAttachment{bad}, "text:oi", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, repo, sender, calls, url := newTestService(t, map[string]string{"PATCH /conversations/9/messages/77": "{}"})
			repo.cfg = savedConfig(url, "42")
			err := s.HandleAgentReply("i1", "9", AgentReplyStruct{MessageId: "77", Content: "oi", ContactPhone: "+5511", Attachments: c.files})
			if got := strings.Join(sender.log, "|"); got != c.want {
				t.Fatalf("enviado %q, esperado %q", got, c.want)
			}
			if (err != nil) != c.fails {
				t.Fatalf("erro = %v", err)
			}
			failed := false
			for _, call := range calls() {
				failed = failed || call.body["status"] == "failed"
			}
			if failed != c.fails {
				t.Fatalf("marcou falha no Chatwoot = %v", failed)
			}
		})
	}
}

func statuses(calls []call) string {
	var out []string
	for _, c := range calls {
		if c.method == "PATCH" {
			out = append(out, fmt.Sprint(c.body["status"]))
		}
	}
	return strings.Join(out, ",")
}

func TestReceiptsUpdateChatwootStatus(t *testing.T) {
	inst := &instance_model.Instance{Id: "i1"}
	receipt := func(id string, typ types.ReceiptType, group bool) *events.Receipt {
		return &events.Receipt{MessageSource: types.MessageSource{IsGroup: group}, MessageIDs: []types.MessageID{types.MessageID(id)}, Type: typ}
	}
	setup := func(t *testing.T) (*chatwootService, *fakeSender, func() []call) {
		s, repo, sender, calls, url := newTestService(t, map[string]string{"PATCH /conversations/9/messages/77": "{}"})
		repo.cfg = savedConfig(url, "42")
		return s, sender, calls
	}
	reply := AgentReplyStruct{MessageId: "77", Content: "oi", ContactPhone: "+5511"}

	t.Run("avança sem repetir nem regredir", func(t *testing.T) {
		s, _, calls := setup(t)
		if err := s.HandleAgentReply("i1", "9", reply); err != nil {
			t.Fatal(err)
		}
		for _, typ := range []types.ReceiptType{types.ReceiptTypeDelivered, types.ReceiptTypeDelivered, types.ReceiptTypeRead, types.ReceiptTypeDelivered, types.ReceiptTypePlayed} {
			s.OnReceipt(inst, receipt("WA1", typ, false))
		}
		if got := statuses(calls()); got != "delivered,read" {
			t.Fatalf("status enviados: %q", got)
		}
	})
	t.Run("recibo antes de gravar o vínculo não se perde", func(t *testing.T) {
		s, sender, calls := setup(t)
		sender.onSend = func(id string) { s.OnReceipt(inst, receipt(id, types.ReceiptTypeDelivered, false)) }
		if err := s.HandleAgentReply("i1", "9", reply); err != nil {
			t.Fatal(err)
		}
		if got := statuses(calls()); got != "delivered" {
			t.Fatalf("status enviados: %q", got)
		}
	})
	t.Run("ignora grupo, recibo próprio e mensagem desconhecida", func(t *testing.T) {
		s, _, calls := setup(t)
		if err := s.HandleAgentReply("i1", "9", reply); err != nil {
			t.Fatal(err)
		}
		s.OnReceipt(inst, receipt("WA1", types.ReceiptTypeRead, true))
		s.OnReceipt(inst, receipt("WA1", types.ReceiptTypeReadSelf, false))
		s.OnReceipt(inst, receipt("OUTRA", types.ReceiptTypeRead, false))
		if got := statuses(calls()); got != "" {
			t.Fatalf("status enviados: %q", got)
		}
	})
}

func TestIncomingMessageReusesConversationOfTheInbox(t *testing.T) {
	const contact = `{"payload":{"contact":{"id":5},"contact_inbox":{"source_id":"src"}}}`
	for name, c := range map[string]struct{ list, wantPath string }{
		"continua na mais recente da mesma inbox": {`{"payload":[{"id":1,"inbox_id":42,"last_activity_at":10},{"id":2,"inbox_id":42,"last_activity_at":20},{"id":3,"inbox_id":8,"last_activity_at":30}]}`, "/conversations/2/messages"},
		"abre nova quando só há em outra inbox":   {`{"payload":[{"id":3,"inbox_id":8,"last_activity_at":30}]}`, "/conversations/6/messages"},
	} {
		t.Run(name, func(t *testing.T) {
			s, repo, _, calls, url := newTestService(t, map[string]string{
				"POST /contacts": contact, "GET /contacts/5/conversations": c.list, "POST /conversations": `{"id":6}`,
				"POST /conversations/2/messages": "{}", "POST /conversations/6/messages": "{}",
			})
			repo.cfg = savedConfig(url, "42")
			if err := s.NotifyIncomingMessage("i1", "5511@s.whatsapp.net", "Fulano", "oi", "", "WA1"); err != nil {
				t.Fatal(err)
			}
			all := calls()
			if got := all[len(all)-1].path; got != c.wantPath {
				t.Fatalf("mensagem foi para %s", got)
			}
			if got := all[len(all)-1].body["source_id"]; got != "WAID:WA1" {
				t.Fatalf("source_id = %v", got)
			}
		})
	}
}

// Contato que já existe na inbox com o cadastro escrito de outro jeito: a mensagem
// tem que cair nele, sem criar um segundo contato.
func TestIncomingMessageFindsContactSavedAnotherWay(t *testing.T) {
	const jid = "558588887777@s.whatsapp.net"
	contact := func(id int, phone, identifier string, inbox int) string {
		return fmt.Sprintf(`{"id":%d,"phone_number":%q,"identifier":%q,"contact_inboxes":[{"source_id":"s","inbox":{"id":%d}}]}`, id, phone, identifier, inbox)
	}
	for name, c := range map[string]struct {
		found  map[string]string // texto buscado -> contatos devolvidos
		wantId string            // "" = cria um novo
	}{
		"nono dígito a mais, sem identifier":   {map[string]string{"+5585988887777": contact(5, "+5585988887777", "", 42)}, "5"},
		"identifier certo, telefone diferente": {map[string]string{jid: contact(5, "+5511900000000", jid, 42)}, "5"},
		"guardado só pelo LID":                 {map[string]string{"123@lid": contact(5, "+123", "123@lid", 42)}, "5"},
		"prefere quem está na inbox": {map[string]string{
			"+558588887777":  contact(9, "+558588887777", jid, 8),
			"+5585988887777": contact(5, "+5585988887777", "", 42),
		}, "5"},
		"ignora resultado parecido": {map[string]string{"+558588887777": contact(9, "+5585888877771", "", 42)}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			created := false
			var sentTo string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path := strings.TrimPrefix(r.URL.Path, "/api/v1/accounts/1")
				switch {
				case path == "/contacts/search":
					_, _ = io.WriteString(w, `{"payload":[`+c.found[r.URL.Query().Get("q")]+`]}`)
				case r.Method == "POST" && path == "/contacts":
					created = true
					_, _ = io.WriteString(w, `{"payload":{"contact":{"id":77},"contact_inbox":{"source_id":"n"}}}`)
				case strings.HasSuffix(path, "/conversations"):
					id := strings.Split(path, "/")[2]
					_, _ = io.WriteString(w, `{"payload":[{"id":`+id+`0,"inbox_id":42,"last_activity_at":1}]}`)
				case strings.HasSuffix(path, "/messages"):
					sentTo = path
					_, _ = io.WriteString(w, "{}")
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()
			s, repo, _, _, _ := newTestService(t, nil)
			repo.cfg = savedConfig(srv.URL, "42")
			s.SetJIDResolver(func(string, types.JID) types.JID { return types.NewJID("123", types.HiddenUserServer) })
			if err := s.NotifyIncomingMessage("i1", jid, "Fulano", "oi", "", "WA1"); err != nil {
				t.Fatal(err)
			}
			want := c.wantId
			if want == "" {
				want = "77"
			}
			if created != (c.wantId == "") || sentTo != "/conversations/"+want+"0/messages" {
				t.Fatalf("criou=%v, mensagem foi para %s", created, sentTo)
			}
		})
	}
}

// Mensagem indecifrável na primeira tentativa: o reenvio do remetente e a cópia do
// celular chegam com o mesmo ID. Só uma pode entrar no Chatwoot.
func TestSameWhatsAppMessageEntersOnce(t *testing.T) {
	const jid = "5511@s.whatsapp.net"
	routes := map[string]string{
		"POST /contacts":                `{"payload":{"contact":{"id":5},"contact_inbox":{"source_id":"src"}}}`,
		"GET /contacts/5/conversations": `{"payload":[{"id":2,"inbox_id":42}]}`,
	}
	const post = "POST /conversations/2/messages"
	sent := func(calls []call) (n int) {
		for _, c := range calls {
			if c.method+" "+c.path == post {
				n++
			}
		}
		return n
	}
	setup := func(t *testing.T) (*chatwootService, func() []call) {
		r := map[string]string{post: "{}"}
		for k, v := range routes {
			r[k] = v
		}
		s, repo, _, calls, url := newTestService(t, r)
		repo.cfg = savedConfig(url, "42")
		return s, calls
	}
	cases := map[string]struct {
		run  func(s *chatwootService, i int) error
		want int
	}{
		"texto recebido repetido": {func(s *chatwootService, _ int) error {
			return s.NotifyIncomingMessage("i1", jid, "Fulano", "oi", "", "3EB0A")
		}, 1},
		"mídia recebida repetida": {func(s *chatwootService, _ int) error {
			return s.NotifyIncomingMedia("i1", jid, "Fulano", []byte("x"), "image/png", "a.png", "", "", "3EB0A")
		}, 1},
		"enviada pelo celular repetida": {func(s *chatwootService, _ int) error {
			return s.NotifyOutgoingMessage("i1", jid, "Fulano", "oi", "", "3EB0A")
		}, 1},
		"mesmo texto em mensagens diferentes": {func(s *chatwootService, i int) error {
			return s.NotifyIncomingMessage("i1", jid, "Fulano", "oi", "", fmt.Sprint("3EB0", i))
		}, 4},
		"mesmo ID em outra instância": {func(s *chatwootService, i int) error {
			return s.NotifyIncomingMessage(fmt.Sprint("i", i), jid, "Fulano", "oi", "", "3EB0A")
		}, 4},
		"sem ID não descarta": {func(s *chatwootService, _ int) error {
			return s.NotifyIncomingMessage("i1", jid, "Fulano", "oi", "", "")
		}, 4},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s, calls := setup(t)
			var wg sync.WaitGroup
			for i := 0; i < 4; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := c.run(s, i); err != nil {
						t.Error(err)
					}
				}()
			}
			wg.Wait()
			if n := sent(calls()); n != c.want {
				t.Fatalf("entraram %d mensagens, esperado %d", n, c.want)
			}
		})
	}

	t.Run("eco repetido da resposta do agente", func(t *testing.T) {
		s, calls := setup(t)
		markAgentSent("WA-AGENTE")
		for i := 0; i < 2; i++ {
			if err := s.NotifyOutgoingMessage("i1", jid, "Fulano", "oi", "", "WA-AGENTE"); err != nil {
				t.Fatal(err)
			}
		}
		if n := sent(calls()); n != 0 {
			t.Fatalf("eco do agente entrou %d vez(es)", n)
		}
	})
}

// Se o Chatwoot recusou a primeira, a segunda entrega ainda pode salvar a mensagem.
func TestOnceInboxRetriesAfterFailureAndExpires(t *testing.T) {
	var o onceInbox
	n := 0
	fail := func() error { n++; return errors.New("fora do ar") }
	ok := func() error { n++; return nil }
	if o.do("i1", "A", fail) == nil {
		t.Fatal("erro sumiu")
	}
	_ = o.do("i1", "A", ok)
	_ = o.do("i1", "A", ok)
	if n != 2 {
		t.Fatalf("executou %d vezes, esperado 2", n)
	}
	o.items["i1|A"].at = time.Now().Add(-onceInboxTTL - time.Minute)
	o.lastSweep = time.Time{}
	_ = o.do("i1", "B", ok)
	if _, still := o.items["i1|A"]; still {
		t.Fatal("registro vencido não foi apagado")
	}
}

// O aviso de conexão responde a um QR code lido; reconectar não pode mexer na fila.
func TestConnectionNoticeOnlyAfterQrCode(t *testing.T) {
	setup := func(t *testing.T, qrConversation string) (*chatwootService, *fakeConfigRepo, func() []call) {
		s, repo, _, calls, url := newTestService(t, map[string]string{
			"POST /contacts":                 `{"payload":{"contact":{"id":5},"contact_inbox":{"source_id":"src"}}}`,
			"POST /conversations":            `{"id":9}`,
			"POST /conversations/9/messages": "{}",
		})
		repo.cfg = savedConfig(url, "42")
		repo.cfg.QrConversationId = qrConversation
		return s, repo, calls
	}

	for name, conversation := range map[string]string{"sem conversa de status": "", "com conversa de status": "9"} {
		t.Run("reconexão "+name, func(t *testing.T) {
			s, _, calls := setup(t, conversation)
			if err := s.NotifyConnected("i1"); err != nil {
				t.Fatal(err)
			}
			if n := len(calls()); n != 0 {
				t.Fatalf("reconexão fez %d chamadas ao Chatwoot", n)
			}
		})
	}

	t.Run("QR code lido avisa uma vez", func(t *testing.T) {
		s, repo, calls := setup(t, "")
		if err := s.NotifyQrCode("i1", []byte("png"), "code"); err != nil {
			t.Fatal(err)
		}
		if repo.cfg.QrConversationId != "9" {
			t.Fatalf("conversa de status = %q", repo.cfg.QrConversationId)
		}
		before := len(calls())
		_ = s.NotifyConnected("outra")
		_ = s.NotifyConnected("i1")
		_ = s.NotifyConnected("i1")
		after := calls()[before:]
		if len(after) != 1 || after[0].path != "/conversations/9/messages" || after[0].body["content"] != connectedMessage {
			t.Fatalf("avisos = %+v", after)
		}
	})

	t.Run("QR code lido enquanto a imagem ainda sobe", func(t *testing.T) {
		s, repo, calls := setup(t, "9")
		uploading, release := make(chan struct{}), make(chan struct{})
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
				close(uploading)
				<-release
			}
			_, _ = io.WriteString(w, "{}")
		}))
		defer proxy.Close()
		direct := repo.cfg.Url
		repo.cfg.Url = proxy.URL
		done := make(chan error, 1)
		go func() { done <- s.NotifyQrCode("i1", []byte("png"), "code") }()
		<-uploading
		repo.cfg.Url = direct
		_ = s.NotifyConnected("i1")
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if all := calls(); len(all) != 1 || all[0].body["content"] != connectedMessage {
			t.Fatalf("avisos = %+v", all)
		}
	})

	t.Run("inbox trocada depois do QR code não cria conversa", func(t *testing.T) {
		s, repo, calls := setup(t, "")
		if err := s.NotifyQrCode("i1", []byte("png"), "code"); err != nil {
			t.Fatal(err)
		}
		repo.cfg.QrConversationId = ""
		before := len(calls())
		_ = s.NotifyConnected("i1")
		if n := len(calls()) - before; n != 0 {
			t.Fatalf("fez %d chamadas", n)
		}
	})
}

func TestJidFromMapping(t *testing.T) {
	for jid, want := range map[string]string{
		"5511999999999@s.whatsapp.net": "5511999999999",
		"133000000000000@lid":          "133000000000000@lid",
		"5511999999999":                "5511999999999",
	} {
		if got := jidFromMapping(jid); got != want {
			t.Errorf("%s: %q, esperado %q", jid, got, want)
		}
	}
}

func TestReplyQueueKeepsOrderAndDoesNotBlock(t *testing.T) {
	var q replyQueue
	var mu sync.Mutex
	var got []int
	var wg sync.WaitGroup
	release := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		q.run("c1", func() {
			defer wg.Done()
			if i == 0 {
				<-release // a primeira demora; as outras têm que esperar por ela
			}
			if i == 3 {
				panic("não pode travar a fila")
			}
			mu.Lock()
			got = append(got, i)
			mu.Unlock()
		})
	}
	other := make(chan struct{})
	q.run("c2", func() { close(other) })
	select {
	case <-other:
	case <-time.After(5 * time.Second):
		t.Fatal("uma conversa lenta travou a outra")
	}
	close(release)
	wg.Wait()
	for i := 1; i < len(got); i++ {
		if got[i] < got[i-1] {
			t.Fatalf("fora de ordem: %v", got)
		}
	}
	if len(got) != 19 {
		t.Fatalf("processadas %d", len(got))
	}
}

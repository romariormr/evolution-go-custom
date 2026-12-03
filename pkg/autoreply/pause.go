package autoreply

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"gorm.io/gorm/clause"

	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
)

// Pausa por contato: quando um humano responde a conversa (pelo celular /
// WhatsApp Web, ou por /send/* da API), a resposta automática fica calada para
// aquele contato por AUTOREPLY_HUMAN_PAUSE_MINUTES (padrão 60; 0 desliga a
// pausa automática — a manual pelos endpoints continua valendo). Envio pela
// API conta como humano por padrão; AUTOREPLY_PAUSE_ON_API=false desliga.
// Campanhas, agendamentos e a própria resposta automática NÃO pausam (não
// passam pelas rotas /send nem geram evento fromMe).

const (
	PauseReasonPhone  = "phone"
	PauseReasonAPI    = "api"
	PauseReasonManual = "manual"

	defaultHumanPause = 60 * time.Minute
	maxPause          = 365 * 24 * time.Hour
)

// Pause cala a resposta automática para um contato até Until.
type Pause struct {
	InstanceId string    `json:"instanceId" gorm:"primaryKey"`
	Jid        string    `json:"jid" gorm:"primaryKey"`
	Until      time.Time `json:"until" gorm:"index"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (Pause) TableName() string { return "auto_reply_pauses" }

type pauseConfig struct {
	human time.Duration // 0 = pausa automática desligada
	onAPI bool
}

func pauseConfigFromEnv() pauseConfig {
	cfg := pauseConfig{human: defaultHumanPause, onAPI: true}
	if v := strings.TrimSpace(os.Getenv("AUTOREPLY_HUMAN_PAUSE_MINUTES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			cfg.human = time.Duration(n) * time.Minute
		}
	}
	if v := strings.TrimSpace(os.Getenv("AUTOREPLY_PAUSE_ON_API")); v != "" {
		cfg.onAPI = !(strings.EqualFold(v, "false") || v == "0" || strings.EqualFold(v, "off"))
	}
	return cfg
}

// canonUser normaliza celular brasileiro para a forma sem o nono dígito
// (55 DD 9XXXXXXXX -> 55 DD XXXXXXXX): o JID do WhatsApp costuma vir sem o 9 e
// quem digita o número na API costuma pôr. Os dois lados passam por aqui.
func canonUser(user string) string {
	if len(user) == 13 && strings.HasPrefix(user, "55") && user[4] == '9' {
		return user[:4] + user[5:]
	}
	return user
}

// pauseKeys devolve as chaves de pausa dos endereços informados (telefone e/ou
// LID da mesma conversa), sem device e sem repetição. Só contatos 1:1.
func pauseKeys(jids ...types.JID) []string {
	var out []string
	seen := map[string]bool{}
	for _, j := range jids {
		if j.IsEmpty() || (j.Server != types.DefaultUserServer && j.Server != types.HiddenUserServer) {
			continue
		}
		j = j.ToNonAD()
		user := j.User
		if j.Server == types.DefaultUserServer {
			user = canonUser(user)
		}
		k := user + "@" + j.Server
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// contactKeys = pauseKeys + a outra forma de cada endereço (LID do telefone /
// telefone do LID), quando o resolvedor estiver ligado. Assim pausa, consulta
// e retomada batem qualquer que seja a forma que chegou em cada ponto.
func (s *Service) contactKeys(instanceId string, jids ...types.JID) []string {
	all := append([]types.JID{}, jids...)
	if s.altJID != nil {
		for _, j := range jids {
			if j.IsEmpty() || (j.Server != types.DefaultUserServer && j.Server != types.HiddenUserServer) {
				continue
			}
			j = j.ToNonAD()
			tries := []types.JID{j}
			if j.Server == types.DefaultUserServer {
				if c := canonUser(j.User); c != j.User {
					tries = append(tries, types.NewJID(c, types.DefaultUserServer))
				}
			}
			for _, t := range tries {
				if a := s.altJID(instanceId, t); !a.IsEmpty() {
					all = append(all, a)
					break
				}
			}
		}
	}
	return pauseKeys(all...)
}

// parseContact aceita número (só dígitos, com ou sem +) ou JID completo.
func parseContact(s string) (types.JID, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "@") {
		j, err := types.ParseJID(s)
		if err != nil {
			return types.EmptyJID, errors.New("number inválido")
		}
		return j, nil
	}
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return types.EmptyJID, errors.New("number é obrigatório")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return types.EmptyJID, errors.New("number deve ter só dígitos (ou ser um JID)")
		}
	}
	return types.NewJID(s, types.DefaultUserServer), nil
}

// pause grava/estende a pausa nas chaves. Nunca encurta uma pausa maior já
// existente (ex.: pausa manual de uma semana não vira 60 min porque o atendente
// mandou outra mensagem).
func (s *Service) pause(instanceId string, keys []string, d time.Duration, reason string) time.Time {
	now := s.now()
	until := now.Add(d)
	for _, k := range keys {
		var cur Pause
		if res := s.db.Where("instance_id = ? AND jid = ?", instanceId, k).Limit(1).Find(&cur); res.Error == nil && res.RowsAffected > 0 && cur.Until.After(until) {
			continue
		}
		p := Pause{InstanceId: instanceId, Jid: k, Until: until, Reason: reason, CreatedAt: now}
		if err := s.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&p).Error; err != nil {
			s.logWarn(instanceId, "[AUTOREPLY] erro ao gravar pausa: %v", err)
		}
	}
	return until
}

func (s *Service) isPaused(instanceId string, keys []string) bool {
	if len(keys) == 0 {
		return false
	}
	var n int64
	if err := s.db.Model(&Pause{}).Where("instance_id = ? AND jid IN ? AND until > ?", instanceId, keys, s.now()).Count(&n).Error; err != nil {
		s.logWarn(instanceId, "[AUTOREPLY] erro ao consultar pausa (%v); respondendo assim mesmo", err)
		return false
	}
	return n > 0
}

// humanOutgoing diz se a mensagem enviada pelo próprio número (celular/Web)
// conta como "humano assumiu a conversa".
func humanOutgoing(info types.MessageInfo, now time.Time) bool {
	if !info.IsFromMe || info.IsGroup {
		return false
	}
	if info.Chat.Server != types.DefaultUserServer && info.Chat.Server != types.HiddenUserServer {
		return false
	}
	if info.Type != "" && info.Type != "text" && info.Type != "media" {
		return false // reação, edição, protocolo
	}
	// backlog da sincronização ao reconectar não é atendimento agora
	return info.Timestamp.IsZero() || now.Sub(info.Timestamp) <= maxMessageAge
}

// OnMessage é o hook de TODA mensagem (RegisterMessageHook). Só olha as
// enviadas pelo próprio número fora desta API (celular, WhatsApp Web).
func (s *Service) OnMessage(instance *instance_model.Instance, evt *events.Message, _ string, _ string) {
	if instance == nil || evt == nil || s.pauseCfg.human <= 0 {
		return
	}
	if !humanOutgoing(evt.Info, s.now()) || len(s.enabledRules(instance.Id)) == 0 {
		return
	}
	keys := s.contactKeys(instance.Id, evt.Info.Chat, evt.Info.RecipientAlt)
	s.pause(instance.Id, keys, s.pauseCfg.human, PauseReasonPhone)
	s.logInfo(instance.Id, "[AUTOREPLY] pausado para %s (resposta pelo celular)", strings.Join(keys, ","))
}

// onAPISend pausa o contato depois de um envio bem-sucedido por /send/*.
func (s *Service) onAPISend(instanceId string, chat types.JID, isGroup bool) {
	if isGroup || len(s.enabledRules(instanceId)) == 0 {
		return
	}
	keys := s.contactKeys(instanceId, chat)
	if len(keys) == 0 {
		return
	}
	s.pause(instanceId, keys, s.pauseCfg.human, PauseReasonAPI)
	s.logInfo(instanceId, "[AUTOREPLY] pausado para %s (envio pela API)", strings.Join(keys, ","))
}

// ---- middleware das rotas /send ----

type captureWriter struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

const maxCapture = 256 * 1024

func (w *captureWriter) Write(b []byte) (int, error) {
	if w.buf.Len() < maxCapture {
		w.buf.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *captureWriter) WriteString(s string) (int, error) {
	if w.buf.Len() < maxCapture {
		w.buf.WriteString(s)
	}
	return w.ResponseWriter.WriteString(s)
}

// sentChat tira o destino da resposta padrão de /send/* ({"data":{"Info":{...}}}).
func sentChat(body []byte) (types.JID, bool, bool) {
	var resp struct {
		Data struct {
			Info struct {
				Chat    string `json:"Chat"`
				IsGroup bool   `json:"IsGroup"`
			} `json:"Info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil || resp.Data.Info.Chat == "" {
		return types.EmptyJID, false, false
	}
	j, err := types.ParseJID(resp.Data.Info.Chat)
	if err != nil {
		return types.EmptyJID, false, false
	}
	return j, resp.Data.Info.IsGroup, true
}

// SendMiddleware vai nas rotas /send (depois do Auth): envio bem-sucedido pela
// API pausa a resposta automática para aquele contato. No-op se desligado.
func (h *Handler) SendMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if h.svc.pauseCfg.human <= 0 || !h.svc.pauseCfg.onAPI {
			c.Next()
			return
		}
		cw := &captureWriter{ResponseWriter: c.Writer}
		c.Writer = cw
		c.Next()
		if cw.Status() != http.StatusOK {
			return
		}
		v, _ := c.Get("instance")
		inst, _ := v.(*instance_model.Instance)
		if inst == nil {
			return
		}
		chat, isGroup, ok := sentChat(cw.buf.Bytes())
		if !ok {
			return
		}
		go h.svc.onAPISend(inst.Id, chat, isGroup)
	}
}

// ---- API (pausar / retomar / listar) ----

func (s *Service) ListPauses(instanceId string) ([]Pause, error) {
	var list []Pause
	err := s.db.Where("instance_id = ? AND until > ?", instanceId, s.now()).Order("until desc").Find(&list).Error
	return list, err
}

// PauseContact pausa manualmente. minutes <= 0 usa o padrão (pausa humana ou 60).
func (s *Service) PauseContact(instanceId, number string, minutes int) ([]string, time.Time, error) {
	j, err := parseContact(number)
	if err != nil {
		return nil, time.Time{}, err
	}
	keys := s.contactKeys(instanceId, j)
	if len(keys) == 0 {
		return nil, time.Time{}, errors.New("só contatos (não grupos/canais)")
	}
	d := time.Duration(minutes) * time.Minute
	if minutes <= 0 {
		d = s.pauseCfg.human
		if d <= 0 {
			d = defaultHumanPause
		}
	}
	if d > maxPause {
		d = maxPause
	}
	return keys, s.pause(instanceId, keys, d, PauseReasonManual), nil
}

// ResumeContact tira a pausa (todas as formas do número/JID informado).
func (s *Service) ResumeContact(instanceId, number string) (int64, error) {
	j, err := parseContact(number)
	if err != nil {
		return 0, err
	}
	keys := s.contactKeys(instanceId, j)
	if len(keys) == 0 {
		return 0, errors.New("só contatos (não grupos/canais)")
	}
	res := s.db.Where("instance_id = ? AND jid IN ?", instanceId, keys).Delete(&Pause{})
	return res.RowsAffected, res.Error
}

// PauseRequest é o corpo de pause/resume. number: telefone (só dígitos, com
// ou sem o nono dígito) ou JID. minutes (só no pause): 0 = padrão.
type PauseRequest struct {
	Number  string `json:"number" example:"5511999999999"`
	Minutes int    `json:"minutes" example:"120"`
}

// ListPauses GET /instance/autoreply/:instanceId/pauses
// @Summary Listar pausas da resposta automática
// @Description Contatos em que a resposta automática está calada agora. A pausa nasce sozinha quando alguém responde o contato pelo celular/WhatsApp Web ou por /send/* (AUTOREPLY_HUMAN_PAUSE_MINUTES, padrão 60; AUTOREPLY_PAUSE_ON_API=false faz só o celular contar) ou manualmente por /pause. reason: phone | api | manual.
// @Tags Auto Reply
// @Produce json
// @Param apikey header string true "Token da instância"
// @Param instanceId path string true "ID da instância"
// @Success 200 {object} gin.H "{\"pauses\":[{\"jid\":\"551199999999@s.whatsapp.net\",\"until\":\"...\",\"reason\":\"phone\"}]}"
// @Failure 403 {object} gin.H "instanceId de outra instância"
// @Router /instance/autoreply/{instanceId}/pauses [get]
func (h *Handler) ListPauses(c *gin.Context) {
	instanceId := c.Param("instanceId")
	if !sameInstance(c, instanceId) {
		return
	}
	list, err := h.svc.ListPauses(instanceId)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"pauses": list})
}

// Pause POST /instance/autoreply/:instanceId/pause {"number","minutes"}
// @Summary Pausar a resposta automática para um contato
// @Description Cala a resposta automática para o contato por "minutes" (0/ausente = padrão AUTOREPLY_HUMAN_PAUSE_MINUTES ou 60; máx. 1 ano). Nunca encurta uma pausa maior já existente. Número com ou sem o nono dígito dá no mesmo; aceita JID (inclusive @lid).
// @Tags Auto Reply
// @Accept json
// @Produce json
// @Param apikey header string true "Token da instância"
// @Param instanceId path string true "ID da instância"
// @Param body body autoreply.PauseRequest true "Contato e duração"
// @Success 200 {object} gin.H "{\"paused\":[\"551199999999@s.whatsapp.net\"],\"until\":\"...\"}"
// @Failure 400 {object} gin.H "number inválido"
// @Router /instance/autoreply/{instanceId}/pause [post]
func (h *Handler) Pause(c *gin.Context) {
	instanceId := c.Param("instanceId")
	if !sameInstance(c, instanceId) {
		return
	}
	var req PauseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	keys, until, err := h.svc.PauseContact(instanceId, req.Number, req.Minutes)
	if err != nil {
		respondErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"paused": keys, "until": until})
}

// Resume POST /instance/autoreply/:instanceId/resume {"number"}
// @Summary Retomar a resposta automática para um contato
// @Description Remove a pausa do contato (todas as formas do número/JID informado). resumed = quantas pausas foram apagadas.
// @Tags Auto Reply
// @Accept json
// @Produce json
// @Param apikey header string true "Token da instância"
// @Param instanceId path string true "ID da instância"
// @Param body body autoreply.PauseRequest true "Contato (minutes é ignorado)"
// @Success 200 {object} gin.H "{\"resumed\":1}"
// @Failure 400 {object} gin.H "number inválido"
// @Router /instance/autoreply/{instanceId}/resume [post]
func (h *Handler) Resume(c *gin.Context) {
	instanceId := c.Param("instanceId")
	if !sameInstance(c, instanceId) {
		return
	}
	var req PauseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	n, err := h.svc.ResumeContact(instanceId, req.Number)
	if err != nil {
		respondErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"resumed": n})
}

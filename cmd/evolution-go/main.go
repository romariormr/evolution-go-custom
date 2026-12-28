package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gomessguii/logger"
	"github.com/joho/godotenv"
	"go.mau.fi/whatsmeow"
	waStore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"

	access_handler "github.com/EvolutionAPI/evolution-go/pkg/access/handler"
	access_model "github.com/EvolutionAPI/evolution-go/pkg/access/model"
	access_repository "github.com/EvolutionAPI/evolution-go/pkg/access/repository"
	access_service "github.com/EvolutionAPI/evolution-go/pkg/access/service"
	"github.com/EvolutionAPI/evolution-go/pkg/autoreply"
	call_handler "github.com/EvolutionAPI/evolution-go/pkg/call/handler"
	call_service "github.com/EvolutionAPI/evolution-go/pkg/call/service"
	"github.com/EvolutionAPI/evolution-go/pkg/campaign"
	chat_handler "github.com/EvolutionAPI/evolution-go/pkg/chat/handler"
	chat_service "github.com/EvolutionAPI/evolution-go/pkg/chat/service"
	chatwoot_handler "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/handler"
	chatwoot_model "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/model"
	chatwoot_repository "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/repository"
	chatwoot_service "github.com/EvolutionAPI/evolution-go/pkg/chatwoot/service"
	community_handler "github.com/EvolutionAPI/evolution-go/pkg/community/handler"
	community_service "github.com/EvolutionAPI/evolution-go/pkg/community/service"
	config "github.com/EvolutionAPI/evolution-go/pkg/config"
	"github.com/EvolutionAPI/evolution-go/pkg/core"
	producer_interfaces "github.com/EvolutionAPI/evolution-go/pkg/events/interfaces"
	nats_producer "github.com/EvolutionAPI/evolution-go/pkg/events/nats"
	rabbitmq_producer "github.com/EvolutionAPI/evolution-go/pkg/events/rabbitmq"
	webhook_producer "github.com/EvolutionAPI/evolution-go/pkg/events/webhook"
	websocket_producer "github.com/EvolutionAPI/evolution-go/pkg/events/websocket"
	group_handler "github.com/EvolutionAPI/evolution-go/pkg/group/handler"
	group_service "github.com/EvolutionAPI/evolution-go/pkg/group/service"
	"github.com/EvolutionAPI/evolution-go/pkg/history"
	instance_handler "github.com/EvolutionAPI/evolution-go/pkg/instance/handler"
	instance_model "github.com/EvolutionAPI/evolution-go/pkg/instance/model"
	instance_repository "github.com/EvolutionAPI/evolution-go/pkg/instance/repository"
	instance_service "github.com/EvolutionAPI/evolution-go/pkg/instance/service"
	label_handler "github.com/EvolutionAPI/evolution-go/pkg/label/handler"
	label_model "github.com/EvolutionAPI/evolution-go/pkg/label/model"
	label_repository "github.com/EvolutionAPI/evolution-go/pkg/label/repository"
	label_service "github.com/EvolutionAPI/evolution-go/pkg/label/service"
	logger_wrapper "github.com/EvolutionAPI/evolution-go/pkg/logger"
	"github.com/EvolutionAPI/evolution-go/pkg/maintenance"
	message_handler "github.com/EvolutionAPI/evolution-go/pkg/message/handler"
	message_model "github.com/EvolutionAPI/evolution-go/pkg/message/model"
	message_repository "github.com/EvolutionAPI/evolution-go/pkg/message/repository"
	message_service "github.com/EvolutionAPI/evolution-go/pkg/message/service"
	auth_middleware "github.com/EvolutionAPI/evolution-go/pkg/middleware"
	newsletter_handler "github.com/EvolutionAPI/evolution-go/pkg/newsletter/handler"
	newsletter_service "github.com/EvolutionAPI/evolution-go/pkg/newsletter/service"
	poll_handler "github.com/EvolutionAPI/evolution-go/pkg/poll/handler"
	"github.com/EvolutionAPI/evolution-go/pkg/restriction"
	routes "github.com/EvolutionAPI/evolution-go/pkg/routes"
	"github.com/EvolutionAPI/evolution-go/pkg/schedule"
	send_handler "github.com/EvolutionAPI/evolution-go/pkg/sendMessage/handler"
	send_service "github.com/EvolutionAPI/evolution-go/pkg/sendMessage/service"
	server_handler "github.com/EvolutionAPI/evolution-go/pkg/server/handler"
	storage_interfaces "github.com/EvolutionAPI/evolution-go/pkg/storage/interfaces"
	minio_storage "github.com/EvolutionAPI/evolution-go/pkg/storage/minio"
	user_handler "github.com/EvolutionAPI/evolution-go/pkg/user/handler"
	user_service "github.com/EvolutionAPI/evolution-go/pkg/user/service"
	whatsmeow_service "github.com/EvolutionAPI/evolution-go/pkg/whatsmeow/service"
	amqp "github.com/rabbitmq/amqp091-go"
)

var devMode = flag.Bool("dev", false, "Enable development mode")

var version = "0.0.0"

// chatwootMessageSenderAdapter implementa chatwoot_service.MessageSender por cima
// do send_service.SendService já existente — evita chatwoot_service importar
// pkg/sendMessage/service direto (ciclo: sendMessage -> whatsmeow -> chatwoot).
type chatwootMessageSenderAdapter struct {
	sendService send_service.SendService
	altJID      func(instanceId string, j types.JID) types.JID
}

// chatJID devolve o chat pelo telefone quando o envio volta com LID. As mensagens
// recebidas chegam pelo telefone, então os dois lados caem no mesmo vínculo.
func (a chatwootMessageSenderAdapter) chatJID(instance *instance_model.Instance, chat types.JID) string {
	if chat.Server == types.HiddenUserServer {
		if pn := a.altJID(instance.Id, chat); !pn.IsEmpty() {
			chat = pn.ToNonAD()
		}
	}
	return chat.String()
}

// Devolvem o ID da mensagem no WhatsApp pro chatwoot_service marcar o envio do
// agente e ignorar o eco fromMe correspondente (anti-loop).
func (a chatwootMessageSenderAdapter) SendText(number, text string, instance *instance_model.Instance) (string, string, error) {
	resp, err := a.sendService.SendText(&send_service.TextStruct{Number: number, Text: text}, instance)
	if err != nil || resp == nil {
		return "", "", err
	}
	return resp.Info.ID, a.chatJID(instance, resp.Info.Chat), nil
}

func (a chatwootMessageSenderAdapter) SendMedia(number string, data []byte, mediaType, filename, caption string, instance *instance_model.Instance) (string, string, error) {
	resp, err := a.sendService.SendMediaFile(&send_service.MediaStruct{
		Number:   number,
		Type:     mediaType,
		Caption:  caption,
		Filename: filename,
	}, data, instance)
	if err != nil || resp == nil {
		return "", "", err
	}
	return resp.Info.ID, a.chatJID(instance, resp.Info.Chat), nil
}

// SendOptions usa botões até 3 opções (limite do WhatsApp) e lista acima disso.
func (a chatwootMessageSenderAdapter) SendOptions(number, text string, options []chatwoot_service.ReplyOption, instance *instance_model.Instance) (string, string, error) {
	var resp *send_service.MessageSendStruct
	var err error
	if len(options) <= 3 {
		buttons := make([]send_service.Button, 0, len(options))
		for _, o := range options {
			buttons = append(buttons, send_service.Button{Type: "reply", DisplayText: o.Title, Id: o.Value})
		}
		resp, err = a.sendService.SendButton(&send_service.ButtonStruct{Number: number, Description: text, Buttons: buttons}, instance)
	} else {
		rows := make([]send_service.Row, 0, len(options))
		for _, o := range options {
			rows = append(rows, send_service.Row{Title: o.Title, RowId: o.Value})
		}
		resp, err = a.sendService.SendList(&send_service.ListStruct{
			Number: number, Description: text, ButtonText: "Ver opções", NativeFlow: true,
			Sections: []send_service.Section{{Rows: rows}},
		}, instance)
	}
	if err != nil {
		return "", "", err
	}
	if resp == nil {
		return "", "", fmt.Errorf("envio sem resposta")
	}
	return resp.Info.ID, a.chatJID(instance, resp.Info.Chat), nil
}

func init() {
	// ldflags -X main.version= sets this at compile time.
	// If not set (or still default), try reading from VERSION file.
	if version == "0.0.0" {
		if v, err := os.ReadFile("VERSION"); err == nil {
			if trimmed := strings.TrimSpace(string(v)); trimmed != "" {
				version = trimmed
			}
		}
	}
}

func setupRouter(db *gorm.DB, authDB *sql.DB, sqliteDB *sql.DB, config *config.Config, conn *amqp.Connection, exPath string, runtimeCtx *core.RuntimeContext) *gin.Engine {
	killChannel := make(map[string](chan bool))
	clientPointer := make(map[string]*whatsmeow.Client)

	loggerWrapper := logger_wrapper.NewLoggerManager(config)

	var rabbitmqProducer producer_interfaces.Producer
	if conn != nil {
		logger.LogInfo("RabbitMQ enabled")
		rabbitmqProducer = rabbitmq_producer.NewRabbitMQProducer(
			conn,
			config.AmqpGlobalEnabled,
			config.AmqpGlobalEvents,
			config.AmqpSpecificEvents,
			config.AmqpUrl,
			loggerWrapper,
		)
	} else {
		// Even if initial connection failed, pass the URL so reconnection can work
		rabbitmqProducer = rabbitmq_producer.NewRabbitMQProducer(
			nil,
			config.AmqpGlobalEnabled,
			config.AmqpGlobalEvents,
			config.AmqpSpecificEvents,
			config.AmqpUrl, // Keep the URL for reconnection attempts
			loggerWrapper,
		)
	}

	var natsProducer producer_interfaces.Producer
	if config.NatsUrl != "" {
		logger.LogInfo("NATS enabled")
		natsProducer = nats_producer.NewNatsProducer(
			config.NatsUrl,
			config.NatsGlobalEnabled,
			config.NatsGlobalEvents,
			loggerWrapper,
		)
	} else {
		natsProducer = nats_producer.NewNatsProducer(
			"",
			false,
			nil,
			loggerWrapper,
		)
	}

	// Log de entregas de webhook: WEBHOOK_DELIVERY_LOG = failures (padrão) | all | off.
	// Retenção: WEBHOOK_DELIVERY_RETENTION_DAYS (padrão 7) e no máximo 2000 por instância.
	webhookProducer := webhook_producer.NewWebhookProducerWithDeliveries(
		config.WebhookUrl, loggerWrapper,
		webhook_producer.NewGormDeliveryStore(db),
		strings.ToLower(strings.TrimSpace(os.Getenv("WEBHOOK_DELIVERY_LOG"))),
	)
	retentionDays, _ := strconv.Atoi(os.Getenv("WEBHOOK_DELIVERY_RETENTION_DAYS"))
	webhookProducer.StartCleanup(retentionDays, 2000)
	websocketProducer := websocket_producer.NewWebsocketProducer(loggerWrapper)

	// Cria filas globais se o RabbitMQ global estiver habilitado
	if config.AmqpGlobalEnabled && conn != nil {
		logger.LogInfo("Creating global RabbitMQ queues...")
		if err := rabbitmqProducer.CreateGlobalQueues(); err != nil {
			logger.LogError("Failed to create global RabbitMQ queues: %v", err)
		} else {
			logger.LogInfo("Global RabbitMQ queues created successfully")
		}
	}

	var mediaStorage storage_interfaces.MediaStorage
	var err error
	if config.MinioEnabled {
		mediaStorage, err = minio_storage.NewMinioMediaStorage(
			config.MinioEndpoint,
			config.MinioAccessKey,
			config.MinioSecretKey,
			config.MinioBucket,
			config.MinioRegion,
			config.MinioUseSSL,
		)
		if err != nil {
			log.Fatal(err)
		}
	}

	instanceRepository := instance_repository.NewInstanceRepository(db)
	messageRepository := message_repository.NewMessageRepository(db)
	labelRepository := label_repository.NewLabelRepository(db)

	chatwootRepository := chatwoot_repository.NewChatwootRepository(db)
	chatwootContactMapRepository := chatwoot_repository.NewChatwootContactMapRepository(db)
	chatwootService := chatwoot_service.NewChatwootService(chatwootRepository, chatwootContactMapRepository, chatwoot_repository.NewChatwootMessageMapRepository(db), instanceRepository, config.ServerUrl, config.ChatwootWebhookSecret)
	chatwootService.StartCleanup()
	chatwootHandler := chatwoot_handler.NewChatwootHandler(chatwootService)

	whatsmeowService := whatsmeow_service.NewWhatsmeowService(
		instanceRepository,
		authDB,
		message_repository.NewMessageRepository(db),
		labelRepository,
		config,
		killChannel,
		clientPointer,
		rabbitmqProducer,
		webhookProducer,
		websocketProducer,
		sqliteDB,
		exPath,
		mediaStorage,
		natsProducer,
		loggerWrapper,
		chatwootService,
	)
	instanceService := instance_service.NewInstanceService(
		instanceRepository,
		killChannel,
		clientPointer,
		whatsmeowService,
		config,
		loggerWrapper,
	)
	sendMessageService := send_service.NewSendService(clientPointer, whatsmeowService, config, loggerWrapper)
	// Troca LID por telefone (e vice-versa) pelo mapa do whatsmeow. Vazio = não sabe.
	resolveAltJID := func(instanceId string, j types.JID) types.JID {
		c := clientPointer[instanceId]
		if c == nil || c.Store == nil || c.Store.LIDs == nil {
			return types.EmptyJID
		}
		var alt types.JID
		var err error
		if j.Server == types.HiddenUserServer {
			alt, err = c.Store.LIDs.GetPNForLID(context.Background(), j)
		} else {
			alt, err = c.Store.LIDs.GetLIDForPN(context.Background(), j)
		}
		if err != nil {
			return types.EmptyJID
		}
		return alt
	}
	chatwootService.SetSender(chatwootMessageSenderAdapter{sendService: sendMessageService, altJID: resolveAltJID})
	chatwootService.SetJIDResolver(resolveAltJID)
	scheduleService := schedule.NewService(db, sendMessageService, instanceRepository, loggerWrapper)
	scheduleService.Start()
	autoReplyService := autoreply.NewService(db, sendMessageService, chatwootService, loggerWrapper)
	autoReplyService.SetJIDResolver(resolveAltJID)
	autoReplyService.StartCleanup()
	whatsmeow_service.RegisterIncomingMessageHook(autoReplyService.HandleIncoming)
	whatsmeow_service.RegisterMessageHook(autoReplyService.OnMessage) // pausa quando o humano responde pelo celular
	restrictionService := restriction.NewService(db)
	whatsmeow_service.RegisterRestrictionHook(restrictionService.OnEvent)
	campaignService := campaign.NewService(db, sendMessageService, instanceRepository, loggerWrapper)
	campaignService.StartWorker()
	whatsmeow_service.RegisterIncomingMessageHook(campaignService.HandleIncoming)
	// Histórico de mensagens (MESSAGE_HISTORY=off desliga a gravação; a
	// consulta continua respondendo o que já foi gravado).
	historyRetention, _ := strconv.Atoi(os.Getenv("MESSAGE_HISTORY_RETENTION_DAYS"))
	historyService := history.NewService(db, loggerWrapper, historyRetention)
	historyService.SetJIDResolver(func(instanceId string, lid types.JID) types.JID {
		c := clientPointer[instanceId]
		if c == nil || c.Store == nil || c.Store.LIDs == nil {
			return types.EmptyJID
		}
		pn, err := c.Store.LIDs.GetPNForLID(context.Background(), lid)
		if err != nil {
			return types.EmptyJID
		}
		return pn
	})
	if strings.ToLower(strings.TrimSpace(os.Getenv("MESSAGE_HISTORY"))) != "off" {
		whatsmeow_service.RegisterMessageHook(historyService.OnMessage)
		whatsmeow_service.RegisterReceiptHook(historyService.OnReceipt)
	whatsmeow_service.RegisterReceiptHook(chatwootService.OnReceipt)
		whatsmeow_service.RegisterHistorySyncHook(historyService.OnHistorySync)
		send_service.SentHook = historyService.OnSent
		whatsmeow_service.MessageForRetry = historyService.ForRetry
	}
	historyService.StartCleanup()
	userService := user_service.NewUserService(clientPointer, whatsmeowService, loggerWrapper)
	messageService := message_service.NewMessageService(clientPointer, messageRepository, whatsmeowService, loggerWrapper)
	chatService := chat_service.NewChatService(clientPointer, whatsmeowService, loggerWrapper, messageRepository)
	groupService := group_service.NewGroupService(clientPointer, whatsmeowService, loggerWrapper, messageRepository)
	callService := call_service.NewCallService(clientPointer, whatsmeowService, loggerWrapper)
	communityService := community_service.NewCommunityService(clientPointer, whatsmeowService, loggerWrapper)
	labelService := label_service.NewLabelService(clientPointer, whatsmeowService, labelRepository, loggerWrapper)
	newsletterService := newsletter_service.NewNewsletterService(clientPointer, whatsmeowService, loggerWrapper)

	// NOVO: PollHandler usando PollService já inicializado no whatsmeowService (evita dupla inicialização)
	pollHandler := poll_handler.NewPollHandler(whatsmeowService.GetPollService(), loggerWrapper)

	r := gin.Default()

	// CORS middleware — must be before everything else
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, Accept, Cache-Control, X-Requested-With, apikey, ApiKey")
		c.Writer.Header().Set("Access-Control-Expose-Headers", "Content-Length")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(200)
			return
		}
		c.Next()
	})

	// Health check real — pinga o Postgres de auth. Público e fora do gate de
	// licença pra Traefik/Portainer detectarem o processo vivo mesmo sem licença.
	r.GET("/healthz", func(c *gin.Context) {
		if authDB != nil {
			if err := authDB.Ping(); err != nil {
				c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unhealthy", "db": err.Error()})
				return
			}
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	r.Use(core.GateMiddleware(runtimeCtx))

	// License routes (always accessible, even without license)
	core.LicenseRoutes(r, runtimeCtx)

	// Repositório de acesso construído aqui (antes do middleware/handler que
	// precisam dele) — accessService/Bootstrap/rotas /access/* continuam
	// abaixo, só a construção do repositório subiu.
	accessRepository := access_repository.NewAccessRepository(db)
	if err := accessRepository.BackfillGroupApiKeys(); err != nil {
		log.Printf("[ACCESS] backfill de chave de API dos grupos falhou: %v", err)
	}

	authMiddleware := auth_middleware.NewMiddleware(config, instanceService, accessRepository)

	routes.NewRouter(
		authMiddleware,
		instance_handler.NewInstanceHandler(instanceService, config, accessRepository, webhookProducer),
		user_handler.NewUserHandler(userService),
		send_handler.NewSendHandler(sendMessageService),
		message_handler.NewMessageHandler(messageService),
		chat_handler.NewChatHandler(chatService),
		group_handler.NewGroupHandler(groupService),
		call_handler.NewCallHandler(callService),
		community_handler.NewCommunityHandler(communityService),
		label_handler.NewLabelHandler(labelService),
		newsletter_handler.NewNewsletterHandler(newsletterService),
		pollHandler,
		server_handler.NewServerHandler(),
		chatwootHandler,
	).WithSchedule(schedule.NewHandler(scheduleService)).
		WithAutoReply(autoreply.NewHandler(autoReplyService)).
		WithCampaign(campaign.NewHandler(campaignService)).
		WithHistory(history.NewHandler(historyService)).
		WithRestriction(restrictionService.Handler).
		AssignRoutes(r)

	// Webhook do Chatwoot (resposta do agente -> WhatsApp). O Chatwoot não manda
	// apikey, então autenticamos por segredo compartilhado na URL/header:
	// configure o Webhook URL com ?token=<CHATWOOT_WEBHOOK_SECRET> (ou header
	// X-Webhook-Token). Sem o env definido, segue aberto (compat) mas avisa —
	// aberto = qualquer um pode forjar msg e forçar download server-side (SSRF).
	if config.ChatwootWebhookSecret == "" {
		log.Printf("[SECURITY] CHATWOOT_WEBHOOK_SECRET não definido — webhook do Chatwoot está PÚBLICO (risco de forja/SSRF). Defina o env e adicione ?token=<segredo> na Webhook URL do Chatwoot.")
	}
	r.POST("/instance/chatwoot/webhook/:instanceId", func(c *gin.Context) {
		if secret := config.ChatwootWebhookSecret; secret != "" {
			got := c.Query("token")
			if got == "" {
				got = c.GetHeader("X-Webhook-Token")
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid webhook token"})
				return
			}
		}
		chatwootHandler.Webhook(c)
	})

	// Controle de acesso (usuários/grupos) — rotas /access/*
	accessService := access_service.NewAccessService(accessRepository, config)
	if err := accessService.Bootstrap(); err != nil {
		log.Printf("[ACCESS] bootstrap falhou: %v", err)
	}
	// Limpeza diária de sessões vencidas e auditoria antiga.
	go func() {
		accessService.Maintenance()
		for range time.Tick(24 * time.Hour) {
			accessService.Maintenance()
		}
	}()
	var logoBaseURL string
	if config.MinioEnabled {
		scheme := "http"
		if config.MinioUseSSL {
			scheme = "https"
		}
		logoBaseURL = fmt.Sprintf("%s://%s/%s", scheme, config.MinioEndpoint, config.MinioBucket)
	}
	access_handler.RegisterRoutes(r, access_handler.NewAccessHandler(accessService, instanceService, mediaStorage, logoBaseURL))

	if config.ConnectOnStartup {
		go whatsmeowService.ConnectOnStartup(config.ClientName)
	}

	// Limpeza periódica de whatsmeow_message_secrets (sem expurgo nativo na lib
	// oficial, cresce pra sempre — ver pkg/maintenance). Desabilitado por padrão
	// (MessageSecretsRetentionDays=0); roda 1x no boot e depois a cada 24h.
	if config.MessageSecretsRetentionDays > 0 {
		go func() {
			runCleanup := func() {
				deleted, err := maintenance.CleanupMessageSecrets(db, authDB, config.MessageSecretsRetentionDays)
				if err != nil {
					logger.LogError("[maintenance] falha na limpeza de message_secrets: %v", err)
				} else if deleted > 0 {
					logger.LogInfo("[maintenance] message_secrets: %d linha(s) removida(s) (retenção %dd)", deleted, config.MessageSecretsRetentionDays)
				}
			}
			runCleanup()
			ticker := time.NewTicker(24 * time.Hour)
			defer ticker.Stop()
			for range ticker.C {
				runCleanup()
			}
		}()
	}

	// Endpoint admin pra disparar a limpeza manualmente (testar sem esperar 24h,
	// ou rodar mesmo com MessageSecretsRetentionDays=0 passando ?days= explícito).
	r.POST("/admin/maintenance/message-secrets-cleanup", authMiddleware.AuthAdmin, func(c *gin.Context) {
		days := config.MessageSecretsRetentionDays
		if v := c.Query("days"); v != "" {
			if parsed, err := strconv.Atoi(v); err == nil {
				days = parsed
			}
		}
		deleted, err := maintenance.CleanupMessageSecrets(db, authDB, days)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"retentionDays": days, "deleted": deleted})
	})

	r.GET("/ws", func(c *gin.Context) {
		token := c.Query("token")
		instanceId := c.Query("instanceId")

		if token != config.GlobalApiKey {
			logger.LogError("Token inválido: %s", token)
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Token inválido"})
			return
		}

		websocket_producer.ServeWs(c.Writer, c.Request, instanceId, websocketProducer)
	})

	return r
}

func migrate(db *gorm.DB) {
	err := db.AutoMigrate(
		&instance_model.Instance{},
		&message_model.Message{},
		&label_model.Label{},
		&access_model.AccessUser{},
		&access_model.AccessGroup{},
		&access_model.AccessUserGroup{},
		&access_model.AccessGroupInstance{},
		&access_model.AccessSetting{},
		&access_model.AccessSession{},
		&access_model.AccessAudit{},
		&chatwoot_model.ChatwootConfig{},
		&chatwoot_model.ChatwootContactMap{},
		&chatwoot_model.ChatwootMessageMap{},
		&webhook_producer.WebhookDelivery{},
		&schedule.ScheduledMessage{},
		&autoreply.Rule{},
		&autoreply.Cooldown{},
		&autoreply.Pause{},
		&restriction.Restriction{},
		&campaign.Campaign{},
		&campaign.Recipient{},
		&campaign.OptOut{},
	)

	if err != nil {
		log.Fatal(err)
	}

	if err := history.Migrate(db); err != nil {
		log.Printf("histórico de mensagens: falha na migração (busca pode ficar lenta): %v", err)
	}
}

func initAuthDB(config *config.Config) (*sql.DB, string, error) {
	if config.PostgresAuthDB != "" {
		return nil, "", nil
	}

	ex, err := os.Executable()
	if err != nil {
		panic(err)
	}
	exPath := filepath.Dir(ex)

	dbDirectory := exPath + "/dbdata"
	_, err = os.Stat(dbDirectory)
	if os.IsNotExist(err) {
		errDir := os.MkdirAll(dbDirectory, 0751)
		if errDir != nil {
			panic("Could not create dbdata directory")
		}
	}

	db, err := sql.Open("sqlite", exPath+"/dbdata/users.db?_pragma=foreign_keys(1)&_busy_timeout=3000")
	if err != nil {
		return nil, "", err
	}

	return db, exPath, nil
}

func initPostgresAuthDB(config *config.Config) (*sql.DB, error) {
	if config.PostgresAuthDB == "" {
		return nil, nil
	}

	if err := config.EnsureDBExists(config.PostgresAuthDB); err != nil {
		logger.LogWarn("Auto-setup auth DB failed (will try connecting anyway): %v", err)
	}

	db, err := sql.Open("postgres", config.PostgresAuthDB)
	if err != nil {
		return nil, fmt.Errorf("erro ao conectar ao banco AUTH PostgreSQL: %v", err)
	}

	// Pool único das sessões do WhatsApp (ver whatsmeow_service.getAuthContainer).
	config.ApplyPool(db, "AUTH")

	err = db.Ping()
	if err != nil {
		return nil, fmt.Errorf("erro ao pingar banco AUTH PostgreSQL: %v", err)
	}

	logger.LogInfo("Conectado ao banco AUTH PostgreSQL com pool configurado")
	return db, nil
}

// @title Evolution GO
// @version 1.0
// @description Evolution GO - whatsmeow
// @description
// @description **Webhooks assinados (HMAC).** Com `WEBHOOK_HMAC_SECRET` definido no servidor, toda entrega de webhook (inclusive reenvio e teste) leva os headers `X-Webhook-Timestamp` (Unix, segundos) e `X-Webhook-Signature: sha256=<hex>`, onde a assinatura é `HMAC-SHA256(segredo, timestamp + "." + corpo cru)`. Para conferir: recalcule sobre o corpo exatamente como chegou, compare em tempo constante e recuse timestamp com mais de 5 minutos. Sem o env, nada muda.
// @description
// @description **Aviso de restrição da conta.** Quando o WhatsApp limita a abertura de conversas novas, chega o webhook `AccountRestriction` (grupo de eventos `CONNECTION`) com `data: {active, enforcementType, endsAt, endsAtUnix}`; o estado fica em `GET /instance/restriction/{instanceId}`.
// @description
// @description **Resposta automática pausada por humano.** Quando alguém responde o contato pelo celular/WhatsApp Web ou por `/send/*`, a resposta automática fica calada para aquele contato por `AUTOREPLY_HUMAN_PAUSE_MINUTES` (padrão 60; `0` desliga). Ver a tag Auto Reply.
func main() {
	flag.Parse()
	if *devMode {
		err := godotenv.Load(".env")
		if err != nil {
			log.Fatal(err)
		}
	}

	cfg := config.Load()

	logger.LogInfo("Starting Evolution GO version %s", version)

	// Define a versao global do WhatsApp Web usada no handshake da conexao (store.waVersion).
	// Isso e separado do store.DeviceProps.Version setado por instancia em whatsmeow.go -- os
	// dois precisam bater com uma versao real, senao o WhatsApp rejeita com "Client outdated (405)"
	// mesmo com o DeviceProps correto. Prioriza WHATSAPP_VERSION_MAJOR/MINOR/PATCH (mesma fonte
	// de verdade do path por instancia); só tenta a raspagem de web.whatsapp.com como fallback,
	// que na pratica retornou numero incorreto (nao é o client_revision real) e nao deve ser a
	// fonte principal.
	if cfg.WhatsappVersionMajor != 0 && cfg.WhatsappVersionMinor != 0 && cfg.WhatsappVersionPatch != 0 {
		waStore.SetWAVersion(waStore.WAVersionContainer{
			uint32(cfg.WhatsappVersionMajor),
			uint32(cfg.WhatsappVersionMinor),
			uint32(cfg.WhatsappVersionPatch),
		})
		logger.LogInfo("Using WhatsApp Web version from config: %d.%d.%d", cfg.WhatsappVersionMajor, cfg.WhatsappVersionMinor, cfg.WhatsappVersionPatch)
	} else if latestVer, err := whatsmeow.GetLatestVersion(context.Background(), nil); err != nil {
		logger.LogWarn("Failed to fetch latest WhatsApp Web version, using built-in fallback: %v", err)
	} else {
		waStore.SetWAVersion(*latestVer)
		logger.LogInfo("Using WhatsApp Web version from web fetch: %s", latestVer.String())
	}

	startTime := time.Now()

	db, err := cfg.CreateUsersDB()
	if err != nil {
		log.Fatal(err)
	}

	// Inicializar PostgreSQL AUTH
	authDB, err := initPostgresAuthDB(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if authDB != nil {
		defer authDB.Close()
	}

	// Manter inicialização do SQLite
	sqliteDB, exPath, err := initAuthDB(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if sqliteDB != nil {
		defer sqliteDB.Close()
	}

	migrate(db)

	// Initialize core DB + license runtime
	core.SetDB(db)
	if err := core.MigrateDB(); err != nil {
		log.Fatal("Failed to migrate runtime_configs: ", err)
	}
	tier := "evolution-go"
	runtimeCtx := core.InitializeRuntime(tier, version, cfg.GlobalApiKey)

	var conn *amqp.Connection

	if cfg.AmqpUrl != "" {
		logger.LogInfo("Attempting to connect to RabbitMQ...")

		// Create connection with heartbeat to prevent timeouts
		amqpConfig := amqp.Config{
			Heartbeat: 30 * time.Second, // Send heartbeat every 30 seconds
			Locale:    "en_US",
		}

		conn, err = amqp.DialConfig(cfg.AmqpUrl, amqpConfig)
		if err != nil {
			logger.LogError("Failed to connect to RabbitMQ, err: %v", err)
			logger.LogInfo("RabbitMQ producer will be created with reconnection capability")
		} else {
			logger.LogInfo("Successfully connected to RabbitMQ with heartbeat enabled")
			defer func(conn *amqp.Connection) {
				err := conn.Close()
				if err != nil {
					logger.LogError("Failed to close RabbitMQ connection, err: %v", err)
				}
			}(conn)
		}
	} else {
		logger.LogInfo("RabbitMQ URL not configured, skipping RabbitMQ connection")
	}

	r := setupRouter(db, authDB, sqliteDB, cfg, conn, exPath, runtimeCtx)

	// Graceful shutdown with heartbeat
	heartbeatCtx, heartbeatCancel := context.WithCancel(context.Background())
	defer heartbeatCancel()

	core.StartHeartbeat(heartbeatCtx, runtimeCtx, startTime)

	srv := &http.Server{
		Addr:    ":" + os.Getenv("SERVER_PORT"),
		Handler: r,
	}

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		logger.LogInfo("Iniciando servidor na porta %s", os.Getenv("SERVER_PORT"))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-quit
	logger.LogInfo("[SHUTDOWN] Signal received, shutting down...")

	// Stop heartbeat loop
	heartbeatCancel()

	core.Shutdown(runtimeCtx)

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.LogError("[SHUTDOWN] Server forced to shutdown: %v", err)
	}

	logger.LogInfo("[SHUTDOWN] Server exited")
}

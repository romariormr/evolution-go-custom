package whatsmeow_service

import (
	"context"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

func isEncryptedEdit(msg *waE2E.Message) bool {
	return msg.GetSecretEncryptedMessage().GetSecretEncType() == waE2E.SecretEncryptedMessage_MESSAGE_EDIT
}

// decryptEdit troca a edição cifrada (SecretEncryptedMessage) pela forma antiga
// (ProtocolMessage MESSAGE_EDIT), que webhook, histórico e Chatwoot já entendem. A
// chave sai da mensagem original: sem ela gravada, devolve erro e não muda o evento.
func decryptEdit(cli *whatsmeow.Client, evt *events.Message) error {
	key := evt.Message.GetSecretEncryptedMessage().GetTargetMessageKey()
	content, err := cli.DecryptSecretEncryptedMessage(context.Background(), evt)
	if err != nil && !evt.Info.SenderAlt.IsEmpty() {
		// A chave pode ter sido derivada com o outro endereço (LID ou telefone).
		alt := *evt
		alt.Info.Sender, alt.Info.SenderAlt = evt.Info.SenderAlt, evt.Info.Sender
		if c, altErr := cli.DecryptSecretEncryptedMessage(context.Background(), &alt); altErr == nil {
			content, err = c, nil
		}
	}
	if err != nil {
		return err
	}

	if inner := content.GetEditedMessage().GetMessage(); inner != nil {
		content = inner
	}
	if pm := content.GetProtocolMessage(); pm.GetEditedMessage() != nil {
		content = pm.GetEditedMessage()
	}
	evt.Message = &waE2E.Message{
		MessageContextInfo: evt.Message.GetMessageContextInfo(),
		ProtocolMessage: &waE2E.ProtocolMessage{
			Key:           key,
			Type:          waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(),
			EditedMessage: content,
			TimestampMS:   proto.Int64(evt.Info.Timestamp.UnixMilli()),
		},
	}
	evt.IsEdit = true
	return nil
}

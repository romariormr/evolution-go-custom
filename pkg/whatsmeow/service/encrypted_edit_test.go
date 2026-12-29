package whatsmeow_service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"testing"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type fakeSecrets struct {
	store.MsgSecretStore
	secret []byte
	sender types.JID
}

func (f fakeSecrets) GetMessageSecret(context.Context, types.JID, types.JID, types.MessageID) ([]byte, types.JID, error) {
	return f.secret, f.sender, nil
}

func TestDecryptEdit(t *testing.T) {
	const origID = "3EB0ORIGINAL"
	secret := bytes.Repeat([]byte{7}, 32)
	lid := types.NewJID("123456", types.HiddenUserServer)
	phone := types.NewJID("5511999990000", types.DefaultUserServer)
	text := &waE2E.Message{Conversation: proto.String("dia 12")}

	// encrypt imita o aparelho do contato, que deriva a chave com o próprio endereço.
	encrypt := func(t *testing.T, sender types.JID, content *waE2E.Message) *waE2E.Message {
		t.Helper()
		plain, err := proto.Marshal(content)
		if err != nil {
			t.Fatal(err)
		}
		key, err := hkdf.Key(sha256.New, secret, nil, origID+sender.String()+sender.String()+"Message Edit", 32)
		if err != nil {
			t.Fatal(err)
		}
		block, _ := aes.NewCipher(key)
		gcm, _ := cipher.NewGCM(block)
		iv := bytes.Repeat([]byte{1}, gcm.NonceSize())
		return &waE2E.Message{SecretEncryptedMessage: &waE2E.SecretEncryptedMessage{
			TargetMessageKey: &waCommon.MessageKey{ID: proto.String(origID), FromMe: proto.Bool(true)},
			SecretEncType:    waE2E.SecretEncryptedMessage_MESSAGE_EDIT.Enum(),
			EncIV:            iv,
			EncPayload:       gcm.Seal(nil, iv, plain, nil),
		}}
	}
	event := func(sender, alt types.JID, msg *waE2E.Message) *events.Message {
		return &events.Message{Message: msg, Info: types.MessageInfo{ID: "EDICAO", MessageSource: types.MessageSource{Chat: sender, Sender: sender, SenderAlt: alt}}}
	}
	client := func(s []byte) *whatsmeow.Client {
		return &whatsmeow.Client{Store: &store.Device{MsgSecrets: fakeSecrets{secret: s, sender: lid}}}
	}
	wrapped := &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), EditedMessage: text}}

	for name, evt := range map[string]*events.Message{
		"conteúdo direto":                event(lid, phone, encrypt(t, lid, text)),
		"conteúdo já embrulhado":         event(lid, phone, encrypt(t, lid, wrapped)),
		"evento com telefone, chave LID": event(phone, lid, encrypt(t, lid, text)),
	} {
		t.Run(name, func(t *testing.T) {
			if err := decryptEdit(client(secret), evt); err != nil {
				t.Fatal(err)
			}
			if got := chatwootText(evt.Message); got != "[editada] dia 12" {
				t.Fatalf("texto = %q", got)
			}
			if id := evt.Message.GetProtocolMessage().GetKey().GetID(); id != origID {
				t.Fatalf("mensagem editada = %q", id)
			}
		})
	}

	t.Run("sem a chave da original mantém o evento e avisa", func(t *testing.T) {
		msg := encrypt(t, lid, text)
		evt := event(lid, phone, msg)
		if err := decryptEdit(client(nil), evt); err == nil {
			t.Fatal("esperava erro")
		}
		if evt.Message != msg || chatwootText(evt.Message) != unreadableEditNotice {
			t.Fatalf("texto = %q", chatwootText(evt.Message))
		}
	})
}

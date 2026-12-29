package whatsmeow_service

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestChatwootText(t *testing.T) {
	edit := func(m *waE2E.Message) *waE2E.Message {
		return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_MESSAGE_EDIT.Enum(), EditedMessage: m}}
	}
	contact := func(name, vcard string) *waE2E.ContactMessage {
		return &waE2E.ContactMessage{DisplayName: proto.String(name), Vcard: proto.String(vcard)}
	}
	const vcard = "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Ana\r\nitem1.TEL;waid=5511999990000:+55 11 99999-0000\r\nitem1.X-ABLabel:Celular\r\nTEL;type=WORK:+55 11 3333-0000\r\nEND:VCARD"

	for name, c := range map[string]struct {
		msg  *waE2E.Message
		want string
	}{
		"nula":           {nil, ""},
		"texto":          {&waE2E.Message{Conversation: proto.String("oi")}, "oi"},
		"texto com link": {&waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: proto.String("oi")}}, "oi"},
		"clique":         {&waE2E.Message{ListResponseMessage: &waE2E.ListResponseMessage{Title: proto.String("Férias")}}, "Férias"},
		"localização": {&waE2E.Message{LocationMessage: &waE2E.LocationMessage{
			Name: proto.String("Praça"), DegreesLatitude: proto.Float64(-3.5), DegreesLongitude: proto.Float64(-38.25)}},
			"📍 Localização\nPraça\nhttps://www.google.com/maps?q=-3.500000,-38.250000"},
		"tempo real": {&waE2E.Message{LiveLocationMessage: &waE2E.LiveLocationMessage{
			DegreesLatitude: proto.Float64(1), DegreesLongitude: proto.Float64(2)}},
			"📍 Localização em tempo real\nhttps://www.google.com/maps?q=1.000000,2.000000"},
		"contato":              {&waE2E.Message{ContactMessage: contact("Ana", vcard)}, "👤 Contato: Ana - +55 11 99999-0000, +55 11 3333-0000"},
		"contato sem telefone": {&waE2E.Message{ContactMessage: contact("Ana", "")}, "👤 Contato: Ana"},
		"vários contatos": {&waE2E.Message{ContactsArrayMessage: &waE2E.ContactsArrayMessage{
			Contacts: []*waE2E.ContactMessage{contact("Ana", "TEL:1"), contact("Bia", "TEL:2")}}},
			"👤 Contato: Ana - 1\n👤 Contato: Bia - 2"},
		"edição de texto":   {edit(&waE2E.Message{Conversation: proto.String("dia 12")}), "[editada] dia 12"},
		"edição de legenda": {edit(&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("novo")}}), "[editada] novo"},
		"edição vazia":      {edit(&waE2E.Message{}), ""},
		"exclusão":          {&waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{Type: waE2E.ProtocolMessage_REVOKE.Enum()}}, ""},
		"reação":            {&waE2E.Message{ReactionMessage: &waE2E.ReactionMessage{Text: proto.String("👍")}}, ""},
		"mídia vai anexada": {&waE2E.Message{ImageMessage: &waE2E.ImageMessage{Caption: proto.String("foto")}}, ""},
	} {
		if got := chatwootText(c.msg); got != c.want {
			t.Errorf("%s: %q, esperado %q", name, got, c.want)
		}
	}
}

package whatsmeow_service

import (
	"fmt"
	"regexp"
	"strings"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

const mediaUnavailableNotice = "[Arquivo não pôde ser baixado; veja no celular]"
const unreadableEditNotice = "[Uma mensagem foi editada; veja o novo texto no celular]"

// chatwootText devolve o que uma mensagem sem mídia mostra no Chatwoot. Vazio para o
// que não é conteúdo (reação, recibo, exclusão) ou é entregue como anexo.
func chatwootText(msg *waE2E.Message) string {
	if pm := msg.GetProtocolMessage(); pm.GetType() == waE2E.ProtocolMessage_MESSAGE_EDIT {
		edited := pm.GetEditedMessage()
		if text := firstFilled(edited.GetConversation(), edited.GetExtendedTextMessage().GetText(), mediaCaption(edited)); text != "" {
			return "[editada] " + text
		}
		return ""
	}
	if isEncryptedEdit(msg) { // só chega cifrada aqui quando não foi possível abrir
		return unreadableEditNotice
	}
	return firstFilled(
		msg.GetConversation(),
		msg.GetExtendedTextMessage().GetText(),
		interactiveReplyText(msg),
		locationText(msg),
		contactText(msg),
	)
}

func mediaCaption(msg *waE2E.Message) string {
	return firstFilled(
		msg.GetImageMessage().GetCaption(),
		msg.GetVideoMessage().GetCaption(),
		msg.GetPtvMessage().GetCaption(),
		msg.GetDocumentMessage().GetCaption(),
	)
}

func locationText(msg *waE2E.Message) string {
	if l := msg.GetLocationMessage(); l != nil {
		return joinFilled("📍 Localização", l.GetName(), l.GetAddress(), mapsLink(l.GetDegreesLatitude(), l.GetDegreesLongitude()))
	}
	if l := msg.GetLiveLocationMessage(); l != nil {
		return joinFilled("📍 Localização em tempo real", l.GetCaption(), mapsLink(l.GetDegreesLatitude(), l.GetDegreesLongitude()))
	}
	return ""
}

func mapsLink(lat, lng float64) string {
	return fmt.Sprintf("https://www.google.com/maps?q=%.6f,%.6f", lat, lng)
}

func contactText(msg *waE2E.Message) string {
	contacts := msg.GetContactsArrayMessage().GetContacts()
	if c := msg.GetContactMessage(); c != nil {
		contacts = []*waE2E.ContactMessage{c}
	}
	lines := make([]string, 0, len(contacts))
	for _, c := range contacts {
		line := "👤 Contato: " + c.GetDisplayName()
		if phones := vcardPhones(c.GetVcard()); len(phones) > 0 {
			line += " - " + strings.Join(phones, ", ")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// Linha de telefone do vCard, com ou sem grupo: "TEL;type=CELL;waid=55...:+55 85 ..."
// ou "item1.TEL:...".
var vcardPhone = regexp.MustCompile(`(?im)^(?:[\w-]+\.)?TEL(?:;[^:\r\n]*)?:([^\r\n]+)`)

func vcardPhones(vcard string) []string {
	var phones []string
	for _, m := range vcardPhone.FindAllStringSubmatch(vcard, -1) {
		if phone := strings.TrimSpace(strings.TrimPrefix(m[1], "tel:")); phone != "" {
			phones = append(phones, phone)
		}
	}
	return phones
}

func joinFilled(values ...string) string {
	filled := make([]string, 0, len(values))
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			filled = append(filled, v)
		}
	}
	return strings.Join(filled, "\n")
}

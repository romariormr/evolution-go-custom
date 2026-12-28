package whatsmeow_service

import (
	"encoding/json"

	"go.mau.fi/whatsmeow/proto/waE2E"
)

// interactiveReplyText devolve o que o contato escolheu ao tocar num botão ou item
// de lista, para o clique aparecer no Chatwoot como mensagem. Vazio se não for clique.
func interactiveReplyText(msg *waE2E.Message) string {
	if r := msg.GetButtonsResponseMessage(); r != nil {
		return firstFilled(r.GetSelectedDisplayText(), r.GetSelectedButtonID())
	}
	if r := msg.GetTemplateButtonReplyMessage(); r != nil {
		return firstFilled(r.GetSelectedDisplayText(), r.GetSelectedID())
	}
	if r := msg.GetListResponseMessage(); r != nil {
		return firstFilled(r.GetTitle(), r.GetSingleSelectReply().GetSelectedRowID())
	}
	if r := msg.GetInteractiveResponseMessage(); r != nil {
		var params struct {
			ID          string `json:"id"`
			DisplayText string `json:"display_text"`
		}
		_ = json.Unmarshal([]byte(r.GetNativeFlowResponseMessage().GetParamsJSON()), &params)
		return firstFilled(r.GetBody().GetText(), params.DisplayText, params.ID)
	}
	return ""
}

func firstFilled(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

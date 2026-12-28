package whatsmeow_service

import (
	"testing"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

func TestInteractiveReplyText(t *testing.T) {
	flow := func(body, params string) *waE2E.Message {
		return &waE2E.Message{InteractiveResponseMessage: &waE2E.InteractiveResponseMessage{
			Body: &waE2E.InteractiveResponseMessage_Body{Text: proto.String(body)},
			InteractiveResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage_{
				NativeFlowResponseMessage: &waE2E.InteractiveResponseMessage_NativeFlowResponseMessage{ParamsJSON: proto.String(params)},
			},
		}}
	}
	cases := map[string]struct {
		msg  *waE2E.Message
		want string
	}{
		"texto comum":          {&waE2E.Message{Conversation: proto.String("oi")}, ""},
		"lista antiga":         {&waE2E.Message{ListResponseMessage: &waE2E.ListResponseMessage{Title: proto.String("Férias")}}, "Férias"},
		"lista atual":          {flow("Férias", `{"id":"5"}`), "Férias"},
		"atual sem corpo":      {flow("", `{"id":"5","display_text":"Férias"}`), "Férias"},
		"atual só com id":      {flow("", `{"id":"5"}`), "5"},
		"parâmetros quebrados": {flow("", `{`), ""},
	}
	for name, c := range cases {
		if got := interactiveReplyText(c.msg); got != c.want {
			t.Errorf("%s: %q, esperado %q", name, got, c.want)
		}
	}
}

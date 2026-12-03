package autoreply

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/types"
)

func TestCanonUserAndPauseKeys(t *testing.T) {
	if got := canonUser("5585997731198"); got != "558597731198" {
		t.Fatalf("celular BR com 9: %s", got)
	}
	if got := canonUser("558597731198"); got != "558597731198" {
		t.Fatalf("já canônico: %s", got)
	}
	if got := canonUser("14155550123"); got != "14155550123" {
		t.Fatalf("não-BR não muda: %s", got)
	}
	pn := types.NewJID("5585997731198", types.DefaultUserServer)
	pn.Device = 3
	lid := types.NewJID("123456789012345", types.HiddenUserServer)
	got := pauseKeys(pn, lid, types.NewJID("558597731198", types.DefaultUserServer), types.EmptyJID,
		types.NewJID("123", types.GroupServer))
	want := []string{"558597731198@s.whatsapp.net", "123456789012345@lid"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pauseKeys: %v want %v", got, want)
	}
}

// Pausa gravada pelo LID (envio pela API) tem que ser achada/retomada pelo
// telefone digitado com ou sem o nono dígito, e vice-versa.
func TestContactKeysResolvesLID(t *testing.T) {
	pn := types.NewJID("558597731198", types.DefaultUserServer)
	lid := types.NewJID("123456789012345", types.HiddenUserServer)
	s := &Service{}
	s.SetJIDResolver(func(_ string, j types.JID) types.JID {
		switch j {
		case pn:
			return lid
		case lid:
			return pn
		}
		return types.EmptyJID
	})
	want := []string{"558597731198@s.whatsapp.net", "123456789012345@lid"}
	for _, in := range []types.JID{pn, types.NewJID("5585997731198", types.DefaultUserServer)} {
		if got := s.contactKeys("i", in); !reflect.DeepEqual(got, want) {
			t.Errorf("%v -> %v want %v", in, got, want)
		}
	}
	if got := s.contactKeys("i", lid); !reflect.DeepEqual(got, []string{"123456789012345@lid", "558597731198@s.whatsapp.net"}) {
		t.Errorf("lid -> %v", got)
	}
	if got := (&Service{}).contactKeys("i", lid); !reflect.DeepEqual(got, []string{"123456789012345@lid"}) {
		t.Errorf("sem resolvedor -> %v", got)
	}
}

func TestParseContact(t *testing.T) {
	for _, in := range []string{"5585997731198", "+5585997731198", "558597731198@s.whatsapp.net"} {
		j, err := parseContact(in)
		if err != nil || pauseKeys(j)[0] != "558597731198@s.whatsapp.net" {
			t.Errorf("%q -> %v %v", in, j, err)
		}
	}
	for _, in := range []string{"", "85 9977", "abc"} {
		if _, err := parseContact(in); err == nil {
			t.Errorf("%q deveria dar erro", in)
		}
	}
}

func TestHumanOutgoing(t *testing.T) {
	user := types.NewJID("5511999999999", types.DefaultUserServer)
	mine := types.MessageInfo{MessageSource: types.MessageSource{Chat: user, IsFromMe: true}, Type: "text", Timestamp: sat}
	if !humanOutgoing(mine, sat) {
		t.Fatal("resposta do celular deveria pausar")
	}
	cases := map[string]types.MessageInfo{
		"recebida": {MessageSource: types.MessageSource{Chat: user}, Type: "text", Timestamp: sat},
		"grupo":    {MessageSource: types.MessageSource{Chat: types.NewJID("1", types.GroupServer), IsGroup: true, IsFromMe: true}, Type: "text", Timestamp: sat},
		"reação":   {MessageSource: types.MessageSource{Chat: user, IsFromMe: true}, Type: "reaction", Timestamp: sat},
		"antiga":   {MessageSource: types.MessageSource{Chat: user, IsFromMe: true}, Type: "text", Timestamp: sat.Add(-time.Hour)},
		"status":   {MessageSource: types.MessageSource{Chat: types.StatusBroadcastJID, IsFromMe: true}, Type: "text", Timestamp: sat},
	}
	for name, info := range cases {
		if humanOutgoing(info, sat) {
			t.Errorf("%s não deveria pausar", name)
		}
	}
}

// sentChat precisa entender a resposta real de /send/* (gin.H{"data": *MessageSendStruct}).
func TestSentChatFromRealResponseShape(t *testing.T) {
	info := types.MessageInfo{MessageSource: types.MessageSource{
		Chat: types.NewJID("558597731198", types.DefaultUserServer), IsFromMe: true,
	}, ID: "3EB0X", Timestamp: sat}
	body, _ := json.Marshal(map[string]any{"message": "success", "data": map[string]any{"Info": info}})
	j, isGroup, ok := sentChat(body)
	if !ok || isGroup || j.String() != "558597731198@s.whatsapp.net" {
		t.Fatalf("sentChat: %v %v %v (body %s)", j, isGroup, ok, body)
	}
	if _, _, ok := sentChat([]byte(`{"error":"x"}`)); ok {
		t.Fatal("resposta de erro não tem destino")
	}
}

func TestPauseConfigFromEnv(t *testing.T) {
	os.Unsetenv("AUTOREPLY_HUMAN_PAUSE_MINUTES")
	os.Unsetenv("AUTOREPLY_PAUSE_ON_API")
	if c := pauseConfigFromEnv(); c.human != time.Hour || !c.onAPI {
		t.Fatalf("padrão: %+v", c)
	}
	os.Setenv("AUTOREPLY_HUMAN_PAUSE_MINUTES", "0")
	os.Setenv("AUTOREPLY_PAUSE_ON_API", "false")
	defer os.Unsetenv("AUTOREPLY_HUMAN_PAUSE_MINUTES")
	defer os.Unsetenv("AUTOREPLY_PAUSE_ON_API")
	if c := pauseConfigFromEnv(); c.human != 0 || c.onAPI {
		t.Fatalf("desligado: %+v", c)
	}
}

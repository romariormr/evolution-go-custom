package chatwoot_service

import (
	"sync"
	"time"
)

// onceInboxTTL cobre o reenvio tardio (celular que estava sem internet).
const onceInboxTTL = 24 * time.Hour

// onceInbox garante que cada mensagem do WhatsApp entre uma vez só no Chatwoot.
// Quando o aparelho não consegue decifrar uma mensagem, o whatsmeow pede o reenvio
// ao remetente e uma cópia ao celular: as duas podem chegar, com o mesmo ID.
//
// Fica em memória: as duas entregas têm segundos de diferença, e perder o registro
// num reinício custa no máximo uma mensagem repetida.
type onceInbox struct {
	mu        sync.Mutex
	items     map[string]*onceItem
	lastSweep time.Time
}

type onceItem struct {
	mu   sync.Mutex
	done bool
	at   time.Time
}

// do executa send se a mensagem ainda não entrou. Uma entrega simultânea espera a
// primeira terminar e só tenta se ela falhou, para não perder a mensagem.
func (o *onceInbox) do(instanceId, waMsgID string, send func() error) error {
	if waMsgID == "" {
		return send()
	}
	item := o.item(instanceId + "|" + waMsgID)
	item.mu.Lock()
	defer item.mu.Unlock()
	if item.done {
		return nil
	}
	err := send()
	item.done = err == nil
	return err
}

func (o *onceInbox) item(key string) *onceItem {
	now := time.Now()
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.items == nil {
		o.items = map[string]*onceItem{}
	}
	if now.Sub(o.lastSweep) > time.Hour {
		for k, v := range o.items {
			if now.Sub(v.at) > onceInboxTTL {
				delete(o.items, k)
			}
		}
		o.lastSweep = now
	}
	item := o.items[key]
	if item == nil {
		item = &onceItem{at: now}
		o.items[key] = item
	}
	return item
}

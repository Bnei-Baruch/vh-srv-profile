package orders

import (
	"testing"

	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
)

// fakeMsg records what the listener did with a message, in order. Methods the
// listener does not use panic through the nil embedded interface.
type fakeMsg struct {
	jetstream.Msg
	data  string
	calls *[]string
}

func (m fakeMsg) Data() []byte { return []byte(m.data) }
func (m fakeMsg) Ack() error   { *m.calls = append(*m.calls, "ack"); return nil }
func (m fakeMsg) Term() error  { *m.calls = append(*m.calls, "term"); return nil }

func TestHandleMessage(t *testing.T) {
	const valid = `{"id":"e1","type":"create_order","payload":{"order_id":7}}`

	record := func(calls *[]string, name string) EventHandler {
		return func(e Event) { *calls = append(*calls, name+":"+e.ID) }
	}

	t.Run("acks after every handler has run", func(t *testing.T) {
		var calls []string
		el := &EventListener{}
		el.RegisterHandler(record(&calls, "first"))
		el.RegisterHandler(record(&calls, "second"))

		el.handleMessage(fakeMsg{data: valid, calls: &calls})

		assert.Equal(t, []string{"first:e1", "second:e1", "ack"}, calls)
	})

	t.Run("a panicking handler skips neither the next one nor the ack", func(t *testing.T) {
		var calls []string
		el := &EventListener{}
		el.RegisterHandler(func(e Event) { _ = e.Payload["missing"].(float64) })
		el.RegisterHandler(record(&calls, "second"))

		assert.NotPanics(t, func() { el.handleMessage(fakeMsg{data: valid, calls: &calls}) })

		assert.Equal(t, []string{"second:e1", "ack"}, calls)
	})

	t.Run("an unparseable message is terminated and never handled", func(t *testing.T) {
		var calls []string
		el := &EventListener{}
		el.RegisterHandler(record(&calls, "first"))

		el.handleMessage(fakeMsg{data: `{"id":`, calls: &calls})

		assert.Equal(t, []string{"term"}, calls)
	})
}

package orders

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"gitlab.bbdev.team/vh/vh-srv-profile/common"
)

const (
	ComponentAPI                     = "api"
	ComponentOfflinePaymentsImporter = "offline_payments_importer"
	ComponentRobokasaImporter        = "robokasa_importer"
	ComponentSpecialImporter         = "special_importer"
	ComponentSpecialActivator        = "special_activator"
	ComponentProfileEventHnadler     = "profile_event_handler"

	TypeCreateAccount     = "create_account"
	TypeUpdateAccount     = "update_account"
	TypeDeleteAccount     = "delete_account"
	TypeHardDeleteAccount = "hard_delete_account"
	TypeMergeAccount      = "merge_account"
	TypeCreateOrder       = "create_order"
	TypeUpdateOrder       = "update_order"
	TypeDeleteOrder       = "delete_order"
	TypeCreatePayment     = "create_payment"
	TypeUpdatePayment     = "update_payment"
	TypeDeletePayment     = "delete_payment"
	TypeDeleteSpecial     = "delete_special"
	TypeCreateSpecial     = "create_special"

	TypeHHRequestCreated   = "hh_request_created"
	TypeHHRequestConcluded = "hh_request_concluded"
)

type Event struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Timestamp time.Time              `json:"timestamp"`
	Component string                 `json:"component"`
	Actor     string                 `json:"actor"`
	Payload   map[string]interface{} `json:"payload"`
}

type EventHandler func(Event)

type EventListener struct {
	nc          *nats.Conn
	js          jetstream.JetStream
	consumer    jetstream.Consumer
	consumerCtx jetstream.ConsumeContext

	handlers []EventHandler
}

// ackWait is how long the server waits for an ack before redelivering. One
// event can take three orders calls of up to 30s each plus the membership
// evaluation, so the default 30s would hand a slow event out twice. It is also
// how long the event in hand waits to come back after a restart; the events
// after it are not held up.
const ackWait = 5 * time.Minute

func NewEventListener() (*EventListener, error) {
	el := new(EventListener)

	var err error
	el.nc, err = nats.Connect(common.Config.NatsUrl)
	if err != nil {
		return nil, fmt.Errorf("nats.Connect: %w", err)
	}

	el.js, err = jetstream.New(el.nc)
	if err != nil {
		return nil, fmt.Errorf("jetstream.New: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	el.consumer, err = el.js.CreateOrUpdateConsumer(ctx, "VH_SRV_ORDERS", jetstream.ConsumerConfig{
		Name:        common.ServiceName,
		Durable:     common.ServiceName,
		Description: "Events listener of vh-srv-profile",
		AckWait:     ackWait,
	})
	if err != nil {
		return nil, fmt.Errorf("jetstream.CreateOrUpdateConsumer: %w", err)
	}

	el.handlers = make([]EventHandler, 0)
	return el, nil
}

func (el *EventListener) Run() error {
	var err error
	// One message at a time: the next is requested only after handleMessage
	// returns, so the events not handled yet stay on the server.
	el.consumerCtx, err = el.consumer.Consume(el.handleMessage, jetstream.PullMaxMessages(1))
	if err != nil {
		return fmt.Errorf("jetstream consumer.Consume: %w", err)
	}

	return nil
}

func (el *EventListener) Close() {
	el.consumerCtx.Stop()
	el.nc.Close()
}

func (el *EventListener) RegisterHandler(handler EventHandler) {
	el.handlers = append(el.handlers, handler)
}

// handleMessage runs the handlers and only then acks, so a restart cannot lose
// an event that was received but not handled. It acks whether or not they
// succeeded: handlers report failures by logging, and redelivering an event
// that makes one panic would repeat the panic forever.
func (el *EventListener) handleMessage(msg jetstream.Msg) {
	slog.Debug("EventListener.handleMessage", slog.Any("data", msg.Data()))

	var event Event
	if err := json.Unmarshal(msg.Data(), &event); err != nil {
		slog.Error("EventListener.handleMessage json.Unmarshal", slog.Any("err", err))
		sentry.CaptureException(err)
		// It will never parse, so tell the server not to send it again.
		if err := msg.Term(); err != nil {
			slog.Error("EventListener.handleMessage term", slog.Any("err", err))
		}
		return
	}

	for _, handler := range el.handlers {
		callHandler(handler, event)
	}

	if err := msg.Ack(); err != nil {
		slog.Error("EventListener.handleMessage ack", slog.Any("err", err),
			slog.String("event_id", event.ID), slog.String("event_type", event.Type))
	}
}

// callHandler runs one handler and reports a panic instead of letting it kill
// the process: this runs on the NATS client's goroutine, which has no recover.
func callHandler(handler EventHandler, event Event) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("EventListener handler panic", slog.Any("panic", r),
				slog.String("event_id", event.ID), slog.String("event_type", event.Type))
			sentry.CurrentHub().Recover(r)
			debug.PrintStack()
		}
	}()

	handler(event)
}

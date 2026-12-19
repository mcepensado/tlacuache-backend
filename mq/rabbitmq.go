package mq

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"tlacuache-backend/config"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Publisher struct {
	conn     *amqp.Connection
	channel  *amqp.Channel
	exchange string
	queue    string
}

func NewPublisher(cfg config.RabbitConfig) (*Publisher, error) {
	conn, err := amqp.Dial(cfg.URI)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err != nil {
		return nil, err
	}

	err = ch.ExchangeDeclare(cfg.Exchange, "topic", true, false, false, false, nil)
	if err != nil {
		return nil, err
	}

	_, err = ch.QueueDeclare(cfg.QueueAlertas, true, false, false, false, nil)
	if err != nil {
		return nil, err
	}

	err = ch.QueueBind(cfg.QueueAlertas, "tlacuache.#", cfg.Exchange, false, nil)
	if err != nil {
		return nil, err
	}

	return &Publisher{
		conn:     conn,
		channel:  ch,
		exchange: cfg.Exchange,
		queue:    cfg.QueueAlertas,
	}, nil
}

func (p *Publisher) PublishEvent(routingKey string, payload interface{}) {
	if p == nil || p.channel == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error serializando evento MQ: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = p.channel.PublishWithContext(ctx, p.exchange, routingKey, false, false, amqp.Publishing{
		ContentType: "application/json",
		Timestamp:   time.Now(),
		Body:        body,
	})
	if err != nil {
		log.Printf("Error publicando evento en RabbitMQ: %v", err)
	}
}

func (p *Publisher) Close() {
	if p.channel != nil {
		p.channel.Close()
	}
	if p.conn != nil {
		p.conn.Close()
	}
}
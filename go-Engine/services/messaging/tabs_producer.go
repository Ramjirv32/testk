package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	defaultTabsQueueURL  = "amqp://guest:guest@localhost:5672/"
	defaultTabsQueueName = "college_8tabs_tasks"
)

type TabTaskMessage struct {
	TaskID      string `json:"task_id"`
	CollegeName string `json:"college_name"`
	Country     string `json:"country"`
	Tab         string `json:"tab"`
	Year        int    `json:"year"`
	Priority    int    `json:"priority"`
	CreatedAt   string `json:"created_at"`
}

var (
	tabsProdMu      sync.Mutex
	tabsProdConn    *amqp.Connection
	tabsProdChannel *amqp.Channel
)

func getTabsRabbitURL() string {
	if url := os.Getenv("RABBITMQ_URL"); url != "" {
		return url
	}
	return defaultTabsQueueURL
}

func getTabsQueueName() string {
	if q := os.Getenv("TABS_RABBITMQ_QUEUE"); q != "" {
		return q
	}
	return defaultTabsQueueName
}

func SectionQueueName(section string) string {
	sec := strings.ToLower(strings.TrimSpace(section))
	if sec == "courses" {
		sec = "ug"
	} else if sec == "student_statistics" {
		sec = "statistics"
	}
	return fmt.Sprintf("college_sec_%s_tasks", sec)
}

func ensureTabsProducer() error {
	tabsProdMu.Lock()
	defer tabsProdMu.Unlock()

	if tabsProdConn != nil && !tabsProdConn.IsClosed() && tabsProdChannel != nil {
		return nil
	}

	conn, err := amqp.Dial(getTabsRabbitURL())
	if err != nil {
		return fmt.Errorf("failed to dial RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("failed to open channel: %w", err)
	}

	tabsProdConn = conn
	tabsProdChannel = ch
	return nil
}

// PublishTabTask publishes a single tab scraping task to RabbitMQ
func PublishTabTask(collegeName, country, tab string, year int) error {
	if err := ensureTabsProducer(); err != nil {
		return err
	}

	if year <= 0 {
		year = time.Now().Year() + 1
	}

	task := TabTaskMessage{
		TaskID:      fmt.Sprintf("%s_%s_%d", strings.ToLower(strings.ReplaceAll(collegeName, " ", "_")), tab, year),
		CollegeName: collegeName,
		Country:     country,
		Tab:         tab,
		Year:        year,
		Priority:    1,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	body, err := json.Marshal(task)
	if err != nil {
		return err
	}

	tabsProdMu.Lock()
	defer tabsProdMu.Unlock()

	qName := SectionQueueName(tab)
	if _, err := tabsProdChannel.QueueDeclare(qName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("failed to declare queue %s: %w", qName, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = tabsProdChannel.PublishWithContext(
		ctx,
		"",
		qName,
		false,
		false,
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent,
			Body:         body,
		},
	)

	if err != nil {
		log.Printf("❌ [Go-Engine Producer] Failed to publish tab task '%s' for '%s': %v", tab, collegeName, err)
		return err
	}

	log.Printf("📬 [Go-Engine Producer] Enqueued Tab Task to RabbitMQ (%s): %s : %s (%s, %d)", qName, tab, collegeName, country, year)
	return nil
}

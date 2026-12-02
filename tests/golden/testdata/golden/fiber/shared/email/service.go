package email

import (
	"context"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	emailmail "github.com/emersion/go-message/mail"
	"github.com/spf13/viper"

	"sandbox/shared/db"
	repopkg "sandbox/shared/repository"
)

// FetchInboundEmails wraps generic fetch for INBOX.
// Uses the sqlc Store (not GORM) for all DB operations.
func FetchInboundEmails(store *repopkg.Store) error {
	return FetchEmailsFromFolder(store, "INBOX", "inbound")
}

// FetchSentEmails wraps generic fetch for Sent Items.
func FetchSentEmails(store *repopkg.Store) error {
	folders := []string{"Sent", "Sent Items", "[Gmail]/Sent Mail"}
	var lastErr error
	for _, folder := range folders {
		if err := FetchEmailsFromFolder(store, folder, "outbound"); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return lastErr
}

// FetchEmailsFromFolder connects to IMAP and fetches emails, persisting them via the sqlc Store.
func FetchEmailsFromFolder(store *repopkg.Store, folderName, direction string) error {
	host := viper.GetString("IMAP_HOST")
	port := viper.GetString("IMAP_PORT")
	user := viper.GetString("IMAP_EMAIL")
	pass := viper.GetString("IMAP_PASSWORD")

	if host == "" || user == "" || pass == "" {
		return fmt.Errorf("IMAP credentials not configured")
	}

	addr := fmt.Sprintf("%s:%s", host, port)
	c, err := client.DialTLS(addr, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to IMAP: %v", err)
	}
	defer c.Logout()

	if err := c.Login(user, pass); err != nil {
		return fmt.Errorf("IMAP login failed: %v", err)
	}

	mbox, err := c.Select(folderName, false)
	if err != nil {
		return fmt.Errorf("failed to select %s: %v", folderName, err)
	}

	if mbox.Messages == 0 {
		return nil
	}

	from := uint32(1)
	if mbox.Messages > 50 {
		from = mbox.Messages - 50
	}
	seqset := new(imap.SeqSet)
	seqset.AddRange(from, mbox.Messages)

	messages := make(chan *imap.Message, 50)
	done := make(chan error, 1)
	var section imap.BodySectionName
	items := []imap.FetchItem{section.FetchItem(), imap.FetchEnvelope, imap.FetchUid}

	go func() {
		done <- c.Fetch(seqset, items, messages)
	}()

	ctx := context.Background()

	for msg := range messages {
		if msg.Envelope == nil || msg.Envelope.MessageId == "" {
			continue
		}

		// Dedup: check if this message_id already exists via sqlc Store.
		_, err := store.EmailGetByMessageID(ctx, msg.Envelope.MessageId)
		if err == nil {
			continue // already exists — skip
		}

		r := msg.GetBody(&section)
		if r == nil {
			continue
		}

		mr, err := emailmail.CreateReader(r)
		if err != nil {
			continue
		}

		body := ""
		isHTML := false

		for {
			p, err := mr.NextPart()
			if err == io.EOF {
				break
			} else if err != nil {
				break
			}

			switch h := p.Header.(type) {
			case *emailmail.InlineHeader:
				contentType, _, _ := h.ContentType()
				if contentType == "text/html" {
					b, _ := io.ReadAll(p.Body)
					body = string(b)
					isHTML = true
				} else if contentType == "text/plain" && body == "" {
					b, _ := io.ReadAll(p.Body)
					body = string(b)
				}
			}
		}

		fromAddr := ""
		if len(msg.Envelope.From) > 0 {
			fromAddr = fmt.Sprintf("%s <%s@%s>", msg.Envelope.From[0].PersonalName, msg.Envelope.From[0].MailboxName, msg.Envelope.From[0].HostName)
		}

		toAddr := ""
		if len(msg.Envelope.To) > 0 {
			toAddr = fmt.Sprintf("%s <%s@%s>", msg.Envelope.To[0].PersonalName, msg.Envelope.To[0].MailboxName, msg.Envelope.To[0].HostName)
		}

		status := "unread"
		status = "read"
		if direction == "outbound" {
			status = "sent"
		}

		// Build the sqlc insert params from the table's insert_columns.
		// Only columns that are actually in the table are set — others are skipped.
		createParams := db.EmailCreateParams{
			MessageID: msg.Envelope.MessageId,
			From:      fromAddr,
			To:        toAddr,
			Subject:   msg.Envelope.Subject,
			Body:      body,
			Direction: direction,
			Status:    status,
			IsHTML:    isHTML,
		}

		if _, err := store.EmailCreate(ctx, createParams); err != nil {
			log.Printf("Error saving email to DB: %v", err)
		}
	}

	if err := <-done; err != nil {
		return fmt.Errorf("IMAP fetch failed: %v", err)
	}

	return nil
}

func extractEmail(addr string) string {
	if !strings.Contains(addr, "<") {
		return strings.TrimSpace(addr)
	}
	parts := strings.Split(addr, "<")
	if len(parts) < 2 {
		return strings.TrimSpace(addr)
	}
	return strings.TrimRight(parts[1], ">")
}

// SaveOutboundEmail tracks an email sent by the system, using the sqlc Store.
func SaveOutboundEmail(store *repopkg.Store, from, to, subject, body string, isHTML bool, userID *string) error {
	ctx := context.Background()
	_, err := store.EmailCreate(ctx, db.EmailCreateParams{
		From:      from,
		To:        to,
		Subject:   subject,
		Body:      body,
		Direction: "outbound",
		Status:    "sent",
		IsHTML:    isHTML,
		UserID:    userID,
	})
	return err
}

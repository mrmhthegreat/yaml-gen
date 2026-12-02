package cron

import (
	"context"
	"log"
)

func init() {
	// Register the placeholder IMAP functions so the cron_jobs rows
	// referencing "imap.FetchInbox" / "imap.SyncInbox" resolve cleanly.
	// Replace these with your real IMAP fetcher after you wire it.
	Register("imap.FetchInbox", FetchInboxPlaceholder)
	Register("imap.SyncInbox", SyncInboxPlaceholder)
}

// FetchInboxPlaceholder is a stub. Replace with: connect to the IMAP server
// using config.IMAPHost / config.IMAPUser / config.IMAPPassword, fetch
// unseen messages, store them in your emails table, mark as read when
// imap.mark_as_read is true. Sample flow:
//
//	func FetchInbox(ctx context.Context) error {
//	    c, err := imap.DialTLS(...)
//	    defer c.Close()
//	    if err != nil { return err }
//	    // ... FETCH 1:* (ENVELOPE BODY[])
//	    // ... for each message: h.Store.CreateEmail(ctx, ...)
//	    // ... if imap.MarkAsRead: STORE \Seen
//	}
func FetchInboxPlaceholder(ctx context.Context) error {
	log.Printf("[cron] imap_email_fetch placeholder — wire your real IMAP fetcher here (see pkg/cron/builtin_imap.go)")
	return nil
}

// SyncInboxPlaceholder is a stub for the inbox/outbox sync job (auto-on when
// imap.fetch_sent = true). Replace with: connect to the IMAP server, list
// the Sent folder, fetch messages sent since the last sync, store them in
// your emails table with folder='sent'.
func SyncInboxPlaceholder(ctx context.Context) error {
	log.Printf("[cron] imap_inbox_sync placeholder — wire your real IMAP inbox/outbox sync here (see pkg/cron/builtin_imap.go)")
	return nil
}

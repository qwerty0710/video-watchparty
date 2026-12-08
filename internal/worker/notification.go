package worker

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/adithya/watchparty/internal/db"
	"github.com/jackc/pgx/v5"
	"net"
	"net/smtp"
	"net/textproto"
	"time"
)

// Terminal failures commit with the consumer receipt so one invalid message cannot block later recipients.
func (w *Worker) discardNotification(ctx context.Context, tx pgx.Tx, id, reason string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO notification_failures(delivery_id,reason) VALUES($1,$2) ON CONFLICT(delivery_id) DO NOTHING`, id, reason); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE notification_deliveries SET recipient_ciphertext=''::bytea,secret_payload_ciphertext=''::bytea,expires_at=app_now(),attempts=attempts+1,last_error=$2 WHERE id=$1`, id, reason)
	return err
}
func (w *Worker) deliver(ctx context.Context, tx pgx.Tx, id string, now time.Time) error {
	var recipientCipher, secretCipher []byte
	var expires, next time.Time
	var delivered *time.Time
	var invitation, challenge *string
	var version int
	err := tx.QueryRow(ctx, `SELECT recipient_ciphertext,secret_payload_ciphertext,expires_at,delivered_at,next_attempt_at,invitation_id::text,challenge_id::text,version FROM notification_deliveries WHERE id=$1 FOR UPDATE`, id).Scan(&recipientCipher, &secretCipher, &expires, &delivered, &next, &invitation, &challenge, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if delivered != nil {
		return nil
	}
	if !expires.After(now) {
		return w.discardNotification(ctx, tx, id, "delivery expired")
	}
	if next.After(now) {
		return errors.New("notification retry not due")
	}
	valid := false
	if invitation != nil {
		// Keep the invitation/version stable until SMTP acknowledges; reissue cannot rotate a link mid-send.
		err = tx.QueryRow(ctx, `SELECT i.version=$2 AND i.expires_at>$3 AND p.expires_at>$3 AND p.status IN('ACTIVE_UNUSED','ACTIVE_USED') FROM invitations i JOIN parties p ON p.id=i.party_id WHERE i.id=$1 FOR SHARE OF i,p`, *invitation, version, now).Scan(&valid)
	} else if challenge != nil {
		err = tx.QueryRow(ctx, `SELECT expires_at>$2 AND consumed_at IS NULL FROM auth_challenges WHERE id=$1 FOR SHARE`, *challenge, now).Scan(&valid)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !valid {
		return w.discardNotification(ctx, tx, id, "source expired or superseded")
	}
	recipient, err := db.DecryptNotification(recipientCipher, w.cfg.EncryptionSecret)
	if err != nil {
		return w.discardNotification(ctx, tx, id, "invalid encrypted recipient")
	}
	secret, err := db.DecryptNotification(secretCipher, w.cfg.EncryptionSecret)
	if err != nil {
		return w.discardNotification(ctx, tx, id, "invalid encrypted payload")
	}
	var payload struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if json.Unmarshal(secret, &payload) != nil {
		return w.discardNotification(ctx, tx, id, "invalid notification payload")
	}
	message, err := NotificationMessage(id, string(recipient), payload.Subject, payload.Body)
	if err != nil {
		return w.discardNotification(ctx, tx, id, "invalid notification headers or size")
	}
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", w.cfg.SMTPAddr)
	if err == nil {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		host, _, _ := net.SplitHostPort(w.cfg.SMTPAddr)
		var client *smtp.Client
		client, err = smtp.NewClient(conn, host)
		if err == nil {
			defer client.Close()
			err = client.Mail("watch-party@example.test")
			if err == nil {
				err = client.Rcpt(string(recipient))
			}
			if err == nil {
				writer, e := client.Data()
				err = e
				if err == nil {
					_, err = writer.Write(message)
					closeErr := writer.Close()
					if err == nil {
						err = closeErr
					}
				}
			}
		} else {
			_ = conn.Close()
		}
	}
	if err != nil {
		var rejection *textproto.Error
		if errors.As(err, &rejection) && rejection.Code >= 500 && rejection.Code < 600 {
			return w.discardNotification(ctx, tx, id, "SMTP permanent rejection")
		}
		return errors.New("SMTP delivery failed")
	}
	_, err = tx.Exec(ctx, `UPDATE notification_deliveries SET delivered_at=app_now(),attempts=attempts+1,last_error=NULL,recipient_ciphertext=''::bytea,secret_payload_ciphertext=''::bytea WHERE id=$1`, id)
	return err
}

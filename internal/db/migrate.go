package db

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"embed"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"io/fs"
)

//go:embed migrations/*.sql
var migrations embed.FS

func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	source, e := fs.Sub(migrations, "migrations")
	if e != nil {
		return e
	}
	database := sql.OpenDB(stdlib.GetPoolConnector(pool))
	defer database.Close()
	provider, e := goose.NewProvider(goose.DialectPostgres, database, source)
	if e != nil {
		return e
	}
	_, e = provider.Up(ctx)
	return e
}
func notificationCipher(secret string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte(secret + ":notification"))
	b, e := aes.NewCipher(key[:])
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}
func EncryptNotification(plain []byte, secret string) ([]byte, error) {
	a, e := notificationCipher(secret)
	if e != nil {
		return nil, e
	}
	nonce := make([]byte, a.NonceSize())
	if _, e = rand.Read(nonce); e != nil {
		return nil, e
	}
	return a.Seal(nonce, nonce, plain, nil), nil
}
func DecryptNotification(data []byte, secret string) ([]byte, error) {
	a, e := notificationCipher(secret)
	if e != nil {
		return nil, e
	}
	if len(data) < a.NonceSize() {
		return nil, fmt.Errorf("invalid ciphertext")
	}
	return a.Open(nil, data[:a.NonceSize()], data[a.NonceSize():], nil)
}

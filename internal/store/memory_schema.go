package store

import (
	"context"
	"database/sql"
	"errors"
	"sync"
)

// Only private :memory: stores share a schema image. Build it in a dedicated
// database that no caller can write to. Never serialize a user's connection.
// The image has the current table definitions but no accounts or settings.
var privateSchema = sync.OnceValues(func() ([]byte, error) {
	db, err := sql.Open("sqlite", sqliteDSN(":memory:"))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	template := &Store{db: db, dbPath: ":memory:"}
	if err := template.createTables(); err != nil {
		return nil, err
	}
	// Migrations seed time-dependent defaults. Each new connection must create
	// its own defaults with the same IDs it would get on a first launch.
	if _, err := db.Exec("DELETE FROM provider_accounts; DELETE FROM sqlite_sequence WHERE name = 'provider_accounts'"); err != nil {
		return nil, err
	}
	var image []byte
	err = withMemoryImage(db, func(conn sqliteImage) error {
		var err error
		image, err = conn.Serialize()
		return err
	})
	return image, err
})

type sqliteImage interface {
	Serialize() ([]byte, error)
	Deserialize([]byte) error
}

func withMemoryImage(db *sql.DB, fn func(sqliteImage) error) error {
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Raw(func(driver any) error {
		sqlite, ok := driver.(sqliteImage)
		if !ok {
			return errors.New("SQLite driver lacks database image support")
		}
		return fn(sqlite)
	})
}

func loadPrivateSchema(db *sql.DB) error {
	image, err := privateSchema()
	if err != nil {
		return err
	}
	// modernc copies the byte slice into the new connection's own SQLite pages.
	return withMemoryImage(db, func(conn sqliteImage) error { return conn.Deserialize(image) })
}

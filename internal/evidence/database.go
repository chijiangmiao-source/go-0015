package evidence

import "context"

type DBConfig struct {
	Path string
	WAL  bool
}

type Database interface {
	Exec(ctx context.Context, statement string) error
	Transact(ctx context.Context, fn func(Transaction) error) error
}

type Transaction interface {
	Exec(ctx context.Context, statement string, args ...any) error
}

type Migrator struct {
	Schema string
}

func (m Migrator) Apply(ctx context.Context, db Database) error {
	return db.Exec(ctx, m.Schema)
}

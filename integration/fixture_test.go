package integration

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/fr33dman/gobox"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/lib/pq"
	"github.com/pressly/goose/v3"

	"github.com/thragg-project/access-manager/internal/core"
	"github.com/thragg-project/access-manager/internal/outbox"
	"github.com/thragg-project/access-manager/internal/repo"
	"github.com/thragg-project/access-manager/internal/services"
	"github.com/thragg-project/access-manager/pkg/database"
	"github.com/thragg-project/access-manager/sql/migrations"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func databaseURL(t *testing.T) string {
	t.Helper()
	raw := os.Getenv("TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}
	u, err := url.Parse(raw)
	must(t, err)
	schema := "access_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	admin, err := sql.Open("postgres", raw)
	must(t, err)
	_, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema)
	must(t, err)
	t.Cleanup(func() {
		defer admin.Close()
		_, err := admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		if err != nil {
			t.Error(err)
		}
	})
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, err := sql.Open("postgres", u.String())
	must(t, err)
	defer db.Close()
	must(
		t,
		gobox.MigrateOutboxTable(
			t.Context(),
			db,
			gobox.Configuration{GooseTableName: "goose_db_version_outbox"},
		),
	)
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	must(t, err)
	_, err = provider.Up(t.Context())
	must(t, err)
	return u.String()
}

var adminIdentity = core.Identity{IdentitySource: "test", ExternalSubject: "admin", Kind: "human"}

func setup(t *testing.T) (*services.Service, *pgxpool.Pool) {
	t.Helper()
	pool, err := database.GetConnectionPool(t.Context(), databaseURL(t))
	must(t, err)
	t.Cleanup(pool.Close)
	svc := services.New(
		repo.Repository{Pool: pool},
		database.NewTransactor(pool),
		outbox.NewPublisher(),
		services.Policy{
			Sources: []string{"test", "second"},
			Admin:   adminIdentity,
			Types:   core.ResourceTypes{"asset": true, "folder": true},
		},
	)
	return svc, pool
}

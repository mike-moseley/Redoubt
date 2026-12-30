package testdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/mike-moseley/redoubt/internal/accounts/queries"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func Start(ctx context.Context) (pool *pgxpool.Pool, cleanup func(), err error) {
	_, runDir, _, ok := runtime.Caller(0)
	if !ok {
		return nil, nil, errors.New("locating testdb source file")
	}

	fpDir := filepath.Dir(runDir)
	migrationsDir := filepath.Join(fpDir, "../../sql/migrations")

	ctr, err := postgres.Run(ctx, "postgres:18", postgres.WithDatabase("test_redoubt"),
		postgres.WithUsername("test"), postgres.WithPassword("test"),
		postgres.BasicWaitStrategies())
	defer func() {
		if err != nil {
			testcontainers.TerminateContainer(ctr)
		}
	}()
	if err != nil {
		return nil, nil, fmt.Errorf("starting container: %w", err)
	}

	dsn, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, nil, fmt.Errorf("getting connection string: %w", err)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("opening db: %w", err)
	}
	defer db.Close()

	err = goose.SetDialect("postgres")
	if err != nil {
		return nil, nil, fmt.Errorf("setting goose dialect: %w", err)
	}

	err = goose.Up(db, migrationsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("running migrations: %w", err)
	}

	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, nil, fmt.Errorf("opening pgx pool: %w", err)
	}
	return pool, func() {
		pool.Close()
		err := testcontainers.TerminateContainer(ctr)
		if err != nil {
			log.Printf("error closing test container: %v", err)
		}
	}, nil
}

func CreateAccount(t *testing.T, pool *pgxpool.Pool, username string) uuid.UUID {
	t.Helper()
	ctx := t.Context()
	q := queries.New(pool)
	row, err := q.CreateAccount(ctx, queries.CreateAccountParams{
		Username:     username,
		PasswordHash: "ver1table-smorg4sb0rd",
	})
	if err != nil {
		t.Fatalf("Error creating account: %v", err)
	}

	return row.ID
}

func CreateCharacterWithXP(t *testing.T, pool *pgxpool.Pool, accountID uuid.UUID, name string, xp int64) queries.Character {
	t.Helper()
	ctx := t.Context()
	q := queries.New(pool)
	character, err := q.CreateCharacter(ctx, queries.CreateCharacterParams{
		AccountID: accountID,
		Name:      name,
	})
	if err != nil {
		t.Fatalf("Error creating character %q: %v", name, err)
	}

	_, err = q.ApplyStats(ctx, queries.ApplyStatsParams{
		XpDelta:     xp,
		GoldDelta:   0,
		DeathsDelta: 0,
		CharacterID: character.ID,
	})
	if err != nil {
		t.Fatalf("Error applying stats for %q: %v", name, err)
	}
	updatedCharacter, err := q.GetCharacterForAccount(ctx, queries.GetCharacterForAccountParams{ID: character.ID, AccountID: character.AccountID})
	if err != nil {
		t.Fatalf("Error getting character %q: %v", name, err)
	}

	return updatedCharacter
}

func PopulateAccounts(t *testing.T, pool *pgxpool.Pool, numAccts int) []uuid.UUID {
	t.Helper()
	accounts := make([]uuid.UUID, 0, numAccts)
	for i := range numAccts {
		account := CreateAccount(t, pool, fmt.Sprintf("acct-%d", i))
		accounts = append(accounts, account)
	}
	return accounts
}

func PopulateCharactersWithXP(t *testing.T, pool *pgxpool.Pool, accounts []uuid.UUID, xp int64, numChars int, namePrefix string) []queries.Character {
	t.Helper()
	characters := make([]queries.Character, 0, numChars)
	for i := range numChars {
		account := accounts[i%len(accounts)]
		character := CreateCharacterWithXP(t, pool, account, fmt.Sprintf("%s-char-%d", namePrefix, i), xp)
		characters = append(characters, character)
	}
	return characters
}

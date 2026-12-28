package config

import (
	"testing"
)

func clearDatabaseEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"DIRECT_DATABASE_URL",
		"DATABASE_URL",
		"POOL_DATABASE_URL",
		"TRANSACTION_DATABASE_URL",
		"MIGRATION_DATABASE_URL",
	} {
		t.Setenv(key, "")
	}
}

func TestResolveDatabaseURLsDirect(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("DIRECT_DATABASE_URL", "postgresql://direct")

	appURL, migrationURL := resolveDatabaseURLs("direct")
	if appURL != "postgresql://direct" {
		t.Fatalf("direct app URL: %q", appURL)
	}
	if migrationURL != "postgresql://direct" {
		t.Fatalf("direct migration URL: %q", migrationURL)
	}
}

func TestResolveDatabaseURLsPooler(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("DIRECT_DATABASE_URL", "postgresql://direct")
	t.Setenv("POOL_DATABASE_URL", "postgresql://pooler")
	t.Setenv("MIGRATION_DATABASE_URL", "postgresql://migration")

	appURL, migrationURL := resolveDatabaseURLs("pooler")
	if appURL != "postgresql://pooler" {
		t.Fatalf("pooler app URL: %q", appURL)
	}
	if migrationURL != "postgresql://migration" {
		t.Fatalf("migration URL: %q", migrationURL)
	}
}

func TestResolveDatabaseURLsTransactionFallback(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("DIRECT_DATABASE_URL", "postgresql://postgres:[PASSWORD]@[HOST]:5432/postgres")
	t.Setenv("POOL_DATABASE_URL", "postgresql://postgres.project:secret@region.pooler.supabase.com:5432/postgres")

	appURL, _ := resolveDatabaseURLs("transaction")
	want := "postgresql://postgres.project:secret@region.pooler.supabase.com:5432/postgres"
	if appURL != want {
		t.Fatalf("transaction fallback URL: %q", appURL)
	}
}

func TestResolveDatabaseURLsPoolerSkipsDirectPlaceholder(t *testing.T) {
	clearDatabaseEnv(t)
	t.Setenv("DIRECT_DATABASE_URL", "postgresql://postgres:[PASSWORD]@[HOST]:5432/postgres")
	t.Setenv("POOL_DATABASE_URL", "postgresql://postgres.project:secret@region.pooler.supabase.com:5432/postgres")

	appURL, migrationURL := resolveDatabaseURLs("pooler")
	want := "postgresql://postgres.project:secret@region.pooler.supabase.com:5432/postgres"
	if appURL != want {
		t.Fatalf("pooler app URL: %q", appURL)
	}
	if migrationURL != want {
		t.Fatalf("pooler migration URL: %q", migrationURL)
	}
}

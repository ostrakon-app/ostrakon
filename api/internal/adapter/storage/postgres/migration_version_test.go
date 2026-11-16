package postgres

import (
	"testing"
	"testing/fstest"
)

func TestLatestMigrationVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]*fstest.MapFile
		want  uint
	}{
		{
			name: "returns highest up migration version",
			files: map[string]*fstest.MapFile{
				"001_accounts.up.sql":               {},
				"001_accounts.down.sql":             {},
				"029_tenant_color.up.sql":           {},
				"030_backfill_trigger_owner.up.sql": {},
			},
			want: 30,
		},
		{
			name:  "no migrations yields zero",
			files: map[string]*fstest.MapFile{},
			want:  0,
		},
		{
			name: "ignores malformed filenames",
			files: map[string]*fstest.MapFile{
				"notes.txt":         {},
				"005_events.up.sql": {},
				"_orphan.up.sql":    {},
				"abc_events.up.sql": {},
			},
			want: 5,
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := latestMigrationVersion(fstest.MapFS(tt.files))
			if err != nil {
				t.Fatalf("latestMigrationVersion() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("latestMigrationVersion() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMigrationLags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		applied uint
		latest  uint
		want    bool
	}{
		{name: "applied behind latest", applied: 29, latest: 30, want: true},
		{name: "applied equals latest", applied: 30, latest: 30, want: false},
		{name: "applied ahead of latest", applied: 31, latest: 30, want: false},
		{name: "fresh database", applied: 0, latest: 30, want: true},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := MigrationLags(tt.applied, tt.latest); got != tt.want {
				t.Fatalf("MigrationLags(%d, %d) = %v, want %v", tt.applied, tt.latest, got, tt.want)
			}
		})
	}
}

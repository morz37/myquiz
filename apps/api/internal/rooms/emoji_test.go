package rooms

import (
	"context"
	"testing"

	"myquiz/internal/db"
)

func TestNormalizeEmojis(t *testing.T) {
	cases := []struct {
		name    string
		in      []string
		want    []string
		wantErr bool
	}{
		{"empty", nil, []string{}, false},
		{"one", []string{"🐷"}, []string{"🐷"}, false},
		{"two", []string{"🐷", "🐮"}, []string{"🐷", "🐮"}, false},
		{"three", []string{"🐷", "🐮", "🐔"}, []string{"🐷", "🐮", "🐔"}, false},
		{"four", []string{"🐷", "🐮", "🐔", "🐤"}, nil, true},
		{"dedupe", []string{"🐷", "🐷", "🐮"}, []string{"🐷", "🐮"}, false},
		{"blank skipped", []string{"", "🐷"}, []string{"🐷"}, false},
		{"zwj sequence", []string{"🏳️‍🌈"}, []string{"🏳️‍🌈"}, false},
		{"flag pair", []string{"🇷🇺"}, []string{"🇷🇺"}, false},
		{"skin tone", []string{"👍🏻"}, []string{"👍🏻"}, false},
		{"concatenated rejected", []string{"🐷🐮"}, nil, true},
		{"ascii rejected", []string{"ab"}, nil, true},
		{"markup rejected", []string{"<img>"}, nil, true},
		{"empty string rune", []string{"  "}, []string{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeEmojis(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v want %v", got, tc.want)
				}
			}
		})
	}
}

func TestEmojiStoreRoundTrip(t *testing.T) {
	pool, err := db.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer pool.Close()
	ctx := context.Background()

	stmts := []string{
		`INSERT INTO users (id, username, password_hash, display_name) VALUES ('u1','h','x','H')`,
		`INSERT INTO quizzes (id, owner_id, title) VALUES ('qz','u1','Q')`,
		`INSERT INTO rooms (id, code, quiz_id, host_id) VALUES ('r1','ABC123','qz','u1')`,
		`INSERT INTO participants (id, room_id, nickname) VALUES ('p1','r1','Ivan')`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			t.Fatalf("seed %q: %v", s, err)
		}
	}

	store := NewStore(pool, "/media")

	p, err := store.GetParticipant(ctx, "p1", "r1")
	if err != nil {
		t.Fatalf("get participant: %v", err)
	}
	if len(p.Emojis) != 0 {
		t.Fatalf("expected empty emojis, got %v", p.Emojis)
	}

	if err := store.SetParticipantEmojis(ctx, "p1", "r1", []string{"🐷", "🐮", "🐔"}); err != nil {
		t.Fatalf("set emojis: %v", err)
	}
	p, err = store.GetParticipant(ctx, "p1", "r1")
	if err != nil {
		t.Fatalf("get participant: %v", err)
	}
	if len(p.Emojis) != 3 || p.Emojis[0] != "🐷" || p.Emojis[2] != "🐔" {
		t.Fatalf("unexpected emojis: %v", p.Emojis)
	}

	// Wrong room must not modify the participant.
	if err := store.SetParticipantEmojis(ctx, "p1", "other", []string{"🚗"}); err != ErrNotInGame {
		t.Fatalf("expected ErrNotInGame, got %v", err)
	}

	// Clearing back to empty works and persists.
	if err := store.SetParticipantEmojis(ctx, "p1", "r1", nil); err != nil {
		t.Fatalf("clear emojis: %v", err)
	}
	p, _ = store.GetParticipant(ctx, "p1", "r1")
	if len(p.Emojis) != 0 {
		t.Fatalf("expected empty after clear, got %v", p.Emojis)
	}
}

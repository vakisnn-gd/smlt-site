package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net"
	"net/url"
	"time"

	_ "github.com/lib/pq"
)

var db *sql.DB

func resolveHost(host string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	r := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			d := net.Dialer{Timeout: 5 * time.Second}
			return d.DialContext(ctx, "udp", "8.8.8.8:53")
		},
	}
	ips, err := r.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("could not resolve %s: %v", host, err)
	}
	for _, ip := range ips {
		if ip.IP.To4() != nil {
			return ip.IP.String(), nil
		}
	}
	return ips[0].IP.String(), nil
}

func initDB() {
	connStr := dbURL

	if u, err := url.Parse(connStr); err == nil && u.Hostname() != "" {
		q := u.Query()
		if q.Get("connect_timeout") == "" {
			q.Set("connect_timeout", "5")
		}
		if q.Get("sslmode") == "" {
			q.Set("sslmode", "require")
		}
		u.RawQuery = q.Encode()

		if resolved, err := resolveHost(u.Hostname()); err == nil {
			log.Printf("[DB] Resolved %s -> %s", u.Hostname(), resolved)
			host := resolved
			if u.Port() != "" {
				host = net.JoinHostPort(resolved, u.Port())
			}
			u.Host = host
			connStr = u.String()
		} else {
			log.Printf("[DB] Resolve warning: %v", err)
			connStr = u.String()
		}
	}

	var err error
	db, err = sql.Open("postgres", connStr)
	if err != nil {
		log.Fatal("Failed to open database:", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(1 * time.Minute)

	// Seed defaults only when the corresponding tables are first created. An
	// intentionally emptied production table must stay empty after a restart.
	var playersTableExists, eventsTableExists bool
	if err := db.QueryRow("SELECT to_regclass('players') IS NOT NULL").Scan(&playersTableExists); err != nil {
		log.Fatal("Failed to inspect players table:", err)
	}
	if err := db.QueryRow("SELECT to_regclass('events') IS NOT NULL").Scan(&eventsTableExists); err != nil {
		log.Fatal("Failed to inspect events table:", err)
	}

	if err := db.Ping(); err != nil {
		log.Fatal("Failed to ping database:", err)
	}

	schema := `
	CREATE TABLE IF NOT EXISTS players (
		id SERIAL PRIMARY KEY,
		rank_order INTEGER NOT NULL DEFAULT 0,
		country VARCHAR(10) NOT NULL DEFAULT 'RU',
		name VARCHAR(30) NOT NULL UNIQUE,
		points DOUBLE PRECISION NOT NULL DEFAULT 0,
		demon VARCHAR(50) NOT NULL DEFAULT '—',
		global_rank INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ DEFAULT NOW(),
		updated_at TIMESTAMPTZ DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_players_points ON players(points DESC);
	CREATE TABLE IF NOT EXISTS player_history (
		id BIGSERIAL PRIMARY KEY,
		player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
		points DOUBLE PRECISION NOT NULL,
		global_rank INTEGER NOT NULL DEFAULT 0,
		recorded_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_player_history_player_time ON player_history(player_id, recorded_at);
	ALTER TABLE players ADD COLUMN IF NOT EXISTS demonlist_id BIGINT;
	ALTER TABLE players ADD COLUMN IF NOT EXISTS demon_placement INTEGER NOT NULL DEFAULT 0;
	CREATE TABLE IF NOT EXISTS rank_changes (
		id BIGSERIAL PRIMARY KEY,
		player_name VARCHAR(30) NOT NULL,
		old_rank INTEGER NOT NULL,
		new_rank INTEGER NOT NULL,
		above_player VARCHAR(30) NOT NULL DEFAULT '',
		below_player VARCHAR(30) NOT NULL DEFAULT '',
		passed_players JSONB NOT NULL DEFAULT '[]'::jsonb,
		country VARCHAR(10) NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	ALTER TABLE rank_changes ADD COLUMN IF NOT EXISTS country VARCHAR(10) NOT NULL DEFAULT '';
	CREATE INDEX IF NOT EXISTS idx_rank_changes_time ON rank_changes(created_at DESC);
	CREATE TABLE IF NOT EXISTS player_events (
		id BIGSERIAL PRIMARY KEY,
		event_type VARCHAR(16) NOT NULL,
		player_name VARCHAR(30) NOT NULL,
		country VARCHAR(10) NOT NULL DEFAULT '',
		detail VARCHAR(160) NOT NULL DEFAULT '',
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	ALTER TABLE player_events ADD COLUMN IF NOT EXISTS detail VARCHAR(160) NOT NULL DEFAULT '';
	CREATE INDEX IF NOT EXISTS idx_player_events_time ON player_events(created_at DESC);
	CREATE TABLE IF NOT EXISTS player_demons (
		player_id INTEGER NOT NULL REFERENCES players(id) ON DELETE CASCADE,
		demon_id BIGINT NOT NULL,
		demon_name VARCHAR(160) NOT NULL,
		first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
		PRIMARY KEY (player_id, demon_id)
	);
	CREATE TABLE IF NOT EXISTS player_demon_sync_state (
		player_id INTEGER PRIMARY KEY REFERENCES players(id) ON DELETE CASCADE,
		initialized_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE TABLE IF NOT EXISTS events (
		id SERIAL PRIMARY KEY,
		video_id VARCHAR(32) NOT NULL,
		title VARCHAR(120) NOT NULL,
		category VARCHAR(20) NOT NULL DEFAULT 'project',
		status VARCHAR(24) NOT NULL DEFAULT 'planned',
		sort_order INTEGER NOT NULL DEFAULT 0,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_events_order ON events(sort_order, id);
	CREATE TABLE IF NOT EXISTS discord_notifications (
		notification_key TEXT PRIMARY KEY,
		created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	);
	CREATE INDEX IF NOT EXISTS idx_discord_notifications_time ON discord_notifications(created_at);
	ALTER TABLE events ADD COLUMN IF NOT EXISTS status VARCHAR(24) NOT NULL DEFAULT 'planned';
	`
	if _, err := db.Exec(schema); err != nil {
		log.Fatal("Failed to create schema:", err)
	}

	// Case-insensitive uniqueness so "Flik" and "flik" cannot coexist.
	// Best-effort: fails if the existing table already has such duplicates.
	if _, err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_players_name_lower ON players (lower(name))"); err != nil {
		log.Printf("[DB] WARN could not enforce case-insensitive unique names: %v", err)
	}

	var count int
	if !playersTableExists {
		seedPlayers()
	}
	if !eventsTableExists {
		seedEventsIfEmpty()
	}
	db.QueryRow("SELECT COUNT(*) FROM players").Scan(&count)
	normalizeStoredEventVideoIDs()
	db.Exec(`INSERT INTO player_history (player_id, points, global_rank)
		SELECT p.id, p.points, p.global_rank FROM players p
		WHERE NOT EXISTS (SELECT 1 FROM player_history h WHERE h.player_id = p.id)`)
	log.Printf("[DB] Connected, %d players", count)
}

// normalizeStoredEventVideoIDs repairs events created before the API accepted
// full YouTube links. The migration is intentionally conservative: only URLs
// that normalize to a valid YouTube ID are changed; invalid records are left
// visible for an administrator to review.
func normalizeStoredEventVideoIDs() {
	rows, err := db.Query("SELECT id, video_id FROM events")
	if err != nil {
		log.Printf("[DB] WARN could not inspect event video IDs: %v", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var stored string
		if err := rows.Scan(&id, &stored); err != nil {
			log.Printf("[DB] WARN could not read event video ID: %v", err)
			continue
		}
		normalized, valid := normalizeYouTubeID(stored)
		if !valid || normalized == stored {
			continue
		}
		if _, err := db.Exec("UPDATE events SET video_id=$1 WHERE id=$2", normalized, id); err != nil {
			log.Printf("[DB] WARN could not normalize event %d video ID: %v", id, err)
			continue
		}
		log.Printf("[DB] Normalized event %d video ID", id)
	}
}

func dbGetEvents() ([]Event, error) {
	rows, err := db.Query("SELECT id, video_id, title, category, COALESCE(status, 'planned'), sort_order FROM events ORDER BY sort_order ASC, id ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var events []Event
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.VideoID, &event.Title, &event.Category, &event.Status, &event.SortOrder); err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

func dbAddEvent(event Event) error {
	var maxOrder int
	if err := db.QueryRow("SELECT COALESCE(MAX(sort_order), -1) FROM events").Scan(&maxOrder); err != nil {
		return err
	}
	_, err := db.Exec("INSERT INTO events (video_id, title, category, status, sort_order) VALUES ($1,$2,$3,$4,$5)", event.VideoID, event.Title, event.Category, event.Status, maxOrder+1)
	return err
}

func dbUpdateEventStatus(id int, status string) error {
	res, err := db.Exec("UPDATE events SET status=$1 WHERE id=$2 AND category='project'", status, id)
	if err != nil {
		return err
	}
	count, _ := res.RowsAffected()
	if count == 0 {
		return fmt.Errorf("коллаб не найден")
	}
	return nil
}

func dbDeleteEvent(id int) error {
	res, err := db.Exec("DELETE FROM events WHERE id=$1", id)
	if err != nil {
		return err
	}
	count, _ := res.RowsAffected()
	if count == 0 {
		return fmt.Errorf("ивент не найден")
	}
	return nil
}

func dbDeletePlayerEvent(id int64) error {
	res, err := db.Exec("DELETE FROM player_events WHERE id=$1", id)
	if err != nil {
		return err
	}
	count, _ := res.RowsAffected()
	if count == 0 {
		return fmt.Errorf("запись не найдена")
	}
	return nil
}

func dbReorderEvents(ids []int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for order, id := range ids {
		if _, err := tx.Exec("UPDATE events SET sort_order=$1 WHERE id=$2", order, id); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

func dbGetPlayers() ([]Player, error) {
	rows, err := db.Query(`SELECT id, rank_order, country, name, points, demon, demon_placement, global_rank,
		COALESCE(demonlist_id, 0), updated_at,
		CASE WHEN EXISTS (SELECT 1 FROM player_demon_sync_state s WHERE s.player_id=players.id)
			THEN (SELECT COUNT(*) FROM player_demons d WHERE d.player_id=players.id) ELSE 0 END
		FROM players ORDER BY points DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var players []Player
	for rows.Next() {
		var p Player
		if err := rows.Scan(&p.ID, &p.Rank, &p.Country, &p.Name, &p.Points, &p.Demon, &p.DemonPlacement, &p.GlobalRank, &p.GDLID, &p.UpdatedAt, &p.CompletedLevels); err != nil {
			continue
		}
		players = append(players, p)
	}
	return players, rows.Err()
}

func dbClaimDiscordNotification(key string) (bool, error) {
	if db == nil {
		return true, nil
	}
	var inserted bool
	err := db.QueryRow(`INSERT INTO discord_notifications(notification_key) VALUES ($1) ON CONFLICT DO NOTHING RETURNING true`, key).Scan(&inserted)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return inserted, err
}

func dbReleaseDiscordNotification(key string) {
	if db != nil {
		_, _ = db.Exec("DELETE FROM discord_notifications WHERE notification_key=$1", key)
	}
}

func beginRankingChange(ctx context.Context) (*sql.Tx, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	// Serialize ranking changes before reading or writing the standings.
	if _, err := tx.Exec("LOCK TABLE players IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		tx.Rollback()
		return nil, err
	}
	return tx, nil
}

func refreshRanks(tx *sql.Tx) error {
	_, err := tx.Exec(`WITH ranked AS (
		SELECT id, ROW_NUMBER() OVER (ORDER BY points DESC, name ASC) AS rn FROM players
	) UPDATE players SET rank_order = ranked.rn FROM ranked WHERE players.id = ranked.id`)
	return err
}

func dbAddPlayer(ctx context.Context, p Player) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := beginRankingChange(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	err = tx.QueryRow(
		"INSERT INTO players (rank_order, country, name, points, demon, global_rank, demonlist_id) VALUES (0, $1, $2, $3, $4, $5, NULLIF($6, 0)) RETURNING id",
		p.Country, p.Name, p.Points, p.Demon, p.GlobalRank, p.GDLID,
	).Scan(&p.ID)
	if err != nil {
		return err
	}
	if err := refreshRanks(tx); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO player_history (player_id, points, global_rank) VALUES ($1,$2,$3)", p.ID, p.Points, p.GlobalRank); err != nil {
		return err
	}
	var rank int
	if err := tx.QueryRow("SELECT rank_order FROM players WHERE id=$1", p.ID).Scan(&rank); err != nil {
		return err
	}
	detail := fmt.Sprintf("#%d", rank)
	if _, err := tx.Exec("INSERT INTO player_events (event_type, player_name, country, detail) VALUES ('added',$1,$2,$3)", p.Name, p.Country, detail); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	notifyPlayerEvent("player-added", fmt.Sprintf("%s **%s** добавлен в список на **#%d место**", countryFlag(p.Country), p.Name, rank))
	return nil
}

func dbUpdatePlayer(ctx context.Context, name string, p Player) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := beginRankingChange(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	before, err := getPlayersTx(tx)
	if err != nil {
		return err
	}
	var id int
	err = tx.QueryRow(
		"UPDATE players SET country=$1, name=$2, points=$3, demon=$4, global_rank=$5, updated_at=NOW() WHERE lower(name) = lower($6) RETURNING id",
		p.Country, p.Name, p.Points, p.Demon, p.GlobalRank, name,
	).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO player_history (player_id, points, global_rank) VALUES ($1,$2,$3)", id, p.Points, p.GlobalRank); err != nil {
		return err
	}
	if err := refreshRanks(tx); err != nil {
		return err
	}
	after, err := getPlayersTx(tx)
	if err != nil {
		return err
	}
	if err := recordRankChange(tx, id, before, after); err != nil {
		return err
	}
	return tx.Commit()
}

func dbGetPlayer(name string) (Player, error) {
	var p Player
	err := db.QueryRow("SELECT id, rank_order, country, name, points, demon, global_rank, COALESCE(demonlist_id, 0) FROM players WHERE lower(name)=lower($1)", name).
		Scan(&p.ID, &p.Rank, &p.Country, &p.Name, &p.Points, &p.Demon, &p.GlobalRank, &p.GDLID)
	return p, err
}

func dbGetHistory(name string) ([]HistoryPoint, error) {
	rows, err := db.Query(`SELECT h.points, h.global_rank, h.recorded_at FROM player_history h JOIN players p ON p.id=h.player_id WHERE lower(p.name)=lower($1) ORDER BY h.recorded_at`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	points := []HistoryPoint{}
	for rows.Next() {
		var point HistoryPoint
		if rows.Scan(&point.Points, &point.GlobalRank, &point.RecordedAt) == nil {
			points = append(points, point)
		}
	}
	return points, rows.Err()
}

func dbDeletePlayer(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := beginRankingChange(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var country string
	if err := tx.QueryRow("DELETE FROM players WHERE lower(name)=lower($1) RETURNING country", name).Scan(&country); err != nil {
		return err
	}
	if err := refreshRanks(tx); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO player_events (event_type, player_name, country, detail) VALUES ('removed',$1,$2,'')", name, country); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	notifyPlayerEvent("player-removed", fmt.Sprintf("%s **%s** удалён из списка", countryFlag(country), name))
	return nil
}

func dbPing(ctx context.Context) error {
	return db.PingContext(ctx)
}

package gamification

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

func (r *Repository) GetUserDisplayName(ctx context.Context, userID string) string {
	var name sql.NullString
	err := r.db.QueryRowContext(ctx, `SELECT name FROM users WHERE id = $1::uuid`, userID).Scan(&name)
	if err != nil || !name.Valid || strings.TrimSpace(name.String) == "" {
		return RPGDefaultHeroName
	}
	return strings.TrimSpace(name.String)
}

func (r *Repository) EnsureRPGCampaign(ctx context.Context, userID, defaultHeroName string) (*RPGCampaign, error) {
	seed := DefaultRPGCampaign(userID, defaultHeroName)
	factionsJSON, _ := json.Marshal(seed.Factions)
	companionsJSON, _ := json.Marshal(seed.Companions)
	inventoryJSON, _ := json.Marshal(seed.Inventory)
	scarsJSON, _ := json.Marshal(seed.Scars)
	flagsJSON, _ := json.Marshal(seed.WorldFlags)

	if _, err := r.db.ExecContext(ctx, `
		INSERT INTO rpg_campaigns (
			user_id, hero_name, hero_title, saga_number, chapter_number, scene_number,
			hp, max_hp, gold, factions_json, companions_json, inventory_json,
			scars_json, world_flags_json, turns_played
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11::jsonb, $12::jsonb, $13::jsonb, $14::jsonb, $15)
		ON CONFLICT (user_id) DO NOTHING`,
		seed.UserID, seed.HeroName, seed.HeroTitle, seed.SagaNumber, seed.ChapterNumber, seed.SceneNumber,
		seed.HP, seed.MaxHP, seed.Gold, string(factionsJSON), string(companionsJSON), string(inventoryJSON),
		string(scarsJSON), string(flagsJSON), seed.TurnsPlayed,
	); err != nil {
		return nil, err
	}

	var c RPGCampaign
	var fRaw, compRaw, invRaw, scarRaw, flagRaw []byte
	err := r.db.QueryRowContext(ctx, `
		SELECT user_id::text, hero_name, hero_title, saga_number, chapter_number, scene_number,
		       hp, max_hp, gold, factions_json, companions_json, inventory_json,
		       scars_json, world_flags_json, turns_played, created_at, updated_at
		FROM rpg_campaigns
		WHERE user_id = $1::uuid`,
		userID,
	).Scan(
		&c.UserID, &c.HeroName, &c.HeroTitle, &c.SagaNumber, &c.ChapterNumber, &c.SceneNumber,
		&c.HP, &c.MaxHP, &c.Gold, &fRaw, &compRaw, &invRaw,
		&scarRaw, &flagRaw, &c.TurnsPlayed, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal(fRaw, &c.Factions)
	_ = json.Unmarshal(compRaw, &c.Companions)
	_ = json.Unmarshal(invRaw, &c.Inventory)
	_ = json.Unmarshal(scarRaw, &c.Scars)
	_ = json.Unmarshal(flagRaw, &c.WorldFlags)
	if len(c.Factions) == 0 {
		c.Factions = seed.Factions
	}
	if len(c.Companions) == 0 {
		c.Companions = seed.Companions
	}
	if c.Inventory == nil {
		c.Inventory = []RPGItem{}
	}
	if c.Scars == nil {
		c.Scars = []RPGScar{}
	}
	if c.WorldFlags == nil {
		c.WorldFlags = []string{}
	}
	RefreshFactionStandings(c.Factions)
	return &c, nil
}

func (r *Repository) SaveRPGCampaign(ctx context.Context, c *RPGCampaign) error {
	RefreshFactionStandings(c.Factions)
	factionsJSON, _ := json.Marshal(c.Factions)
	companionsJSON, _ := json.Marshal(c.Companions)
	inventoryJSON, _ := json.Marshal(c.Inventory)
	scarsJSON, _ := json.Marshal(c.Scars)
	flagsJSON, _ := json.Marshal(c.WorldFlags)

	_, err := r.db.ExecContext(ctx, `
		UPDATE rpg_campaigns
		SET hero_name = $2,
		    hero_title = $3,
		    saga_number = $4,
		    chapter_number = $5,
		    scene_number = $6,
		    hp = $7,
		    max_hp = $8,
		    gold = $9,
		    factions_json = $10::jsonb,
		    companions_json = $11::jsonb,
		    inventory_json = $12::jsonb,
		    scars_json = $13::jsonb,
		    world_flags_json = $14::jsonb,
		    turns_played = $15,
		    updated_at = NOW()
		WHERE user_id = $1::uuid`,
		c.UserID, c.HeroName, c.HeroTitle, c.SagaNumber, c.ChapterNumber, c.SceneNumber,
		c.HP, c.MaxHP, c.Gold, string(factionsJSON), string(companionsJSON), string(inventoryJSON),
		string(scarsJSON), string(flagsJSON), c.TurnsPlayed,
	)
	return err
}

func scanRPGTurn(row interface{ Scan(dest ...any) error }) (*RPGTurn, error) {
	var t RPGTurn
	var enemyRaw, apRaw, optsRaw, deltasRaw []byte
	var chosenID, statUsed, outcome, resNarr sql.NullString
	var rollD20, statBonus, totalRoll, diff sql.NullInt64
	var playedAt sql.NullTime

	err := row.Scan(
		&t.ID, &t.UserID, &t.TurnDate, &t.SourceDate,
		&t.SagaNumber, &t.ChapterNumber, &t.SceneNumber, &t.SceneType,
		&t.Location, &t.Title, &t.Narrative, &t.YesterdayHook,
		&enemyRaw, &t.APEarned, &apRaw, &optsRaw,
		&chosenID, &rollD20, &statUsed, &statBonus, &totalRoll, &diff,
		&outcome, &resNarr, &deltasRaw, &t.AIProvider, &playedAt, &t.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if len(enemyRaw) > 0 && string(enemyRaw) != "null" {
		var e RPGEnemy
		if json.Unmarshal(enemyRaw, &e) == nil && e.Name != "" {
			t.Enemy = &e
		}
	}
	_ = json.Unmarshal(apRaw, &t.APBreakdown)
	_ = json.Unmarshal(optsRaw, &t.Options)
	if t.APBreakdown == nil {
		t.APBreakdown = []RPGAPSource{}
	}
	if t.Options == nil {
		t.Options = []RPGOption{}
	}
	if chosenID.Valid {
		s := chosenID.String
		t.ChosenOptionID = &s
	}
	if rollD20.Valid {
		v := int(rollD20.Int64)
		t.RollD20 = &v
	}
	if statUsed.Valid {
		s := statUsed.String
		t.StatUsed = &s
	}
	if statBonus.Valid {
		v := int(statBonus.Int64)
		t.StatBonus = &v
	}
	if totalRoll.Valid {
		v := int(totalRoll.Int64)
		t.TotalRoll = &v
	}
	if diff.Valid {
		v := int(diff.Int64)
		t.Difficulty = &v
	}
	if outcome.Valid {
		s := outcome.String
		t.Outcome = &s
	}
	if resNarr.Valid {
		s := resNarr.String
		t.ResolutionNarrative = &s
	}
	if len(deltasRaw) > 0 && string(deltasRaw) != "null" {
		var d RPGStateDeltas
		if json.Unmarshal(deltasRaw, &d) == nil {
			t.StateDeltas = &d
		}
	}
	if playedAt.Valid {
		pt := playedAt.Time
		t.PlayedAt = &pt
	}
	return &t, nil
}

const rpgTurnSelectCols = `
	id, user_id::text, TO_CHAR(turn_date, 'YYYY-MM-DD'), TO_CHAR(source_date, 'YYYY-MM-DD'),
	saga_number, chapter_number, scene_number, scene_type,
	location, title, narrative, yesterday_hook,
	enemy_json, ap_earned, ap_breakdown_json, options_json,
	chosen_option_id, roll_d20, stat_used, stat_bonus, total_roll, difficulty,
	outcome, resolution_narrative, state_deltas_json, ai_provider, played_at, created_at`

func (r *Repository) GetRPGTurnByDate(ctx context.Context, userID, turnDate string) (*RPGTurn, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT`+rpgTurnSelectCols+`
		FROM rpg_turns
		WHERE user_id = $1::uuid AND turn_date = $2::date`,
		userID, turnDate,
	)
	t, err := scanRPGTurn(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return t, err
}

func (r *Repository) InsertRPGTurn(ctx context.Context, t *RPGTurn) (*RPGTurn, error) {
	var enemyParam any
	if t.Enemy != nil {
		b, _ := json.Marshal(t.Enemy)
		enemyParam = string(b)
	}
	apRaw, _ := json.Marshal(t.APBreakdown)
	optsRaw, _ := json.Marshal(t.Options)

	row := r.db.QueryRowContext(ctx, `
		INSERT INTO rpg_turns (
			user_id, turn_date, source_date, saga_number, chapter_number, scene_number,
			scene_type, location, title, narrative, yesterday_hook, enemy_json,
			ap_earned, ap_breakdown_json, options_json, ai_provider
		)
		VALUES (
			$1::uuid, $2::date, $3::date, $4, $5, $6,
			$7, $8, $9, $10, $11, $12::jsonb,
			$13, $14::jsonb, $15::jsonb, $16
		)
		ON CONFLICT (user_id, turn_date) DO NOTHING
		RETURNING`+rpgTurnSelectCols,
		t.UserID, t.TurnDate, t.SourceDate, t.SagaNumber, t.ChapterNumber, t.SceneNumber,
		t.SceneType, t.Location, t.Title, t.Narrative, t.YesterdayHook, enemyParam,
		t.APEarned, string(apRaw), string(optsRaw), t.AIProvider,
	)
	inserted, err := scanRPGTurn(row)
	if errors.Is(err, sql.ErrNoRows) {
		// Concurrent request inserted today's turn first; read and return it.
		return r.GetRPGTurnByDate(ctx, t.UserID, t.TurnDate)
	}
	return inserted, err
}

func (r *Repository) UpdateRPGTurnResolution(ctx context.Context, t *RPGTurn) error {
	deltasRaw, _ := json.Marshal(t.StateDeltas)
	_, err := r.db.ExecContext(ctx, `
		UPDATE rpg_turns
		SET chosen_option_id = $2,
		    roll_d20 = $3,
		    stat_used = $4,
		    stat_bonus = $5,
		    total_roll = $6,
		    difficulty = $7,
		    outcome = $8,
		    resolution_narrative = $9,
		    state_deltas_json = $10::jsonb,
		    played_at = $11
		WHERE id = $1 AND user_id = $12::uuid`,
		t.ID, t.ChosenOptionID, t.RollD20, t.StatUsed, t.StatBonus, t.TotalRoll, t.Difficulty,
		t.Outcome, t.ResolutionNarrative, string(deltasRaw), t.PlayedAt, t.UserID,
	)
	return err
}

func (r *Repository) ListRecentRPGTurns(ctx context.Context, userID string, limit int, playedOnly bool) ([]RPGTurn, error) {
	if limit <= 0 || limit > 50 {
		limit = 15
	}
	query := `
		SELECT` + rpgTurnSelectCols + `
		FROM rpg_turns
		WHERE user_id = $1::uuid`
	if playedOnly {
		query += ` AND played_at IS NOT NULL`
	}
	query += ` ORDER BY turn_date DESC LIMIT $2`

	rows, err := r.db.QueryContext(ctx, query, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]RPGTurn, 0, limit)
	for rows.Next() {
		t, scanErr := scanRPGTurn(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

// ActiveRPGUser holds the user ID and timezone needed by the nightly RPG Dungeon Master scheduler.
type ActiveRPGUser struct {
	UserID   string
	Timezone string
}

// ListActiveRPGUsers returns all active users with their configured timezone (default Europe/Madrid).
func (r *Repository) ListActiveRPGUsers(ctx context.Context) ([]ActiveRPGUser, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT u.id::text, COALESCE(NULLIF(TRIM(us.timezone), ''), 'Europe/Madrid')
		FROM users u
		LEFT JOIN user_settings us ON us.user_id = u.id
		WHERE u.is_active = TRUE`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ActiveRPGUser, 0)
	for rows.Next() {
		var u ActiveRPGUser
		if scanErr := rows.Scan(&u.UserID, &u.Timezone); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

package postgres

import (
	"context"
	"strings"

	"telesrv/cmd/respegram/internal/domain"
)

// CardRegistry returns every account that has a balance or a custom card. It is
// public by design: the native client renders other users' profile cards from
// this list, without asking MTProto for a special update.
func (db *DB) CardRegistry(ctx context.Context) ([]domain.CardPublic, error) {
	rows, err := db.q.Query(ctx, `
		SELECT u.id,
		       COALESCE(NULLIF(TRIM(u.first_name || ' ' || u.last_name), ''), u.username, ''),
		       COALESCE(u.username, ''),
		       COALESCE(mu.balance, 0) * 10000000 + COALESCE(tb.balance_nanoton, 0),
		       COALESCE(sb.balance, 0),
		       COALESCE(c.address, ''),
		       COALESCE(p.color_id, -1),
		       COALESCE(p.nft_row_id, 0),
		       COALESCE(p.nft_slug, ''),
		       COALESCE(p.nft_num, 0),
		       COALESCE(p.nft_x, 0.5),
		       COALESCE(p.nft_y, 0.5),
		       COALESCE(p.nft_scale, 0.231),
		       COALESCE(p.nft_rotation, 0)
		FROM users u
		LEFT JOIN LATERAL (
			SELECT balance FROM respegram_market_users
			WHERE server_user_id = u.id ORDER BY id LIMIT 1
		) mu ON TRUE
		LEFT JOIN ton_balances tb ON tb.user_id = u.id
		LEFT JOIN stars_balances sb ON sb.user_id = u.id
		LEFT JOIN respegram_card_prefs p ON p.user_id = u.id
		LEFT JOIN respegram_ton_cards c ON c.user_id = u.id
		WHERE u.deleted_at IS NULL
		  AND (COALESCE(mu.balance, 0) > 0 OR COALESCE(tb.balance_nanoton, 0) > 0 OR COALESCE(sb.balance, 0) > 0 OR p.user_id IS NOT NULL)
		ORDER BY u.id`)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := make([]domain.CardPublic, 0, 64)
	for rows.Next() {
		var c domain.CardPublic
		if err := rows.Scan(&c.UserID, &c.Name, &c.Username, &c.TON, &c.Stars, &c.TONAddress,
			&c.ColorID, &c.NFTRowID, &c.NFTSlug, &c.NFTNum,
			&c.NFTX, &c.NFTY, &c.NFTScale, &c.NFTRotation); err != nil {
			return nil, wrap(err)
		}
		out = append(out, c)
	}
	return out, wrap(rows.Err())
}

func (db *DB) CardPrefs(ctx context.Context, userID int64) (domain.CardPrefs, error) {
	var p domain.CardPrefs
	err := db.q.QueryRow(ctx, `
		SELECT user_id, color_id, nft_row_id, nft_slug, nft_num,
		       nft_x, nft_y, nft_scale, nft_rotation, updated_at
		FROM respegram_card_prefs WHERE user_id = $1`, userID).
		Scan(&p.UserID, &p.ColorID, &p.NFTRowID, &p.NFTSlug, &p.NFTNum,
			&p.NFTX, &p.NFTY, &p.NFTScale, &p.NFTRotation, &p.UpdatedAt)
	return p, wrap(err)
}

func (db *DB) SetCardPrefs(ctx context.Context, p domain.CardPrefs) error {
	_, err := db.q.Exec(ctx, `
		INSERT INTO respegram_card_prefs
			(user_id, color_id, nft_row_id, nft_slug, nft_num,
			 nft_x, nft_y, nft_scale, nft_rotation, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
		ON CONFLICT (user_id) DO UPDATE SET
			color_id = EXCLUDED.color_id,
			nft_row_id = EXCLUDED.nft_row_id,
			nft_slug = EXCLUDED.nft_slug,
			nft_num = EXCLUDED.nft_num,
			nft_x = EXCLUDED.nft_x,
			nft_y = EXCLUDED.nft_y,
			nft_scale = EXCLUDED.nft_scale,
			nft_rotation = EXCLUDED.nft_rotation,
			updated_at = now()`,
		p.UserID, p.ColorID, p.NFTRowID, p.NFTSlug, p.NFTNum,
		p.NFTX, p.NFTY, p.NFTScale, p.NFTRotation)
	return wrap(err)
}

func (db *DB) SetTONCardAddress(ctx context.Context, userID int64, address string) error {
	if _, err := db.q.Exec(ctx, `
		INSERT INTO respegram_ton_cards (user_id, address) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET address = EXCLUDED.address, updated_at = now()`, userID, address); err != nil {
		return wrap(err)
	}
	return nil
}

func (db *DB) PrimaryServerID(ctx context.Context) (int64, error) {
	var id int64
	err := db.q.QueryRow(ctx, `SELECT id FROM respegram_market_servers ORDER BY id LIMIT 1`).Scan(&id)
	return id, wrap(err)
}

func (db *DB) ResolveUsername(ctx context.Context, username string) (int64, error) {
	username = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(username), "@"))
	var id int64
	err := db.q.QueryRow(ctx, `
		SELECT u.id FROM users u
		WHERE u.deleted_at IS NULL AND (
			(u.username <> '' AND lower(u.username) = lower($1))
			OR EXISTS (
				SELECT 1 FROM peer_usernames p
				WHERE p.username_lower = lower($1)
				  AND p.peer_type = 'user' AND p.peer_id = u.id AND p.active
			)
			OR EXISTS (
				SELECT 1 FROM collectible_usernames c
				WHERE c.username_lower = lower($1)
				  AND c.owner_peer_type = 'user' AND c.owner_peer_id = u.id
				  AND c.status <> 'burned'
			)
		)
		LIMIT 1`, username).Scan(&id)
	return id, wrap(err)
}

// CardHistory joins the actual TON ledger and messenger Stars ledger. The
// latter includes a peer for transfers where the main server recorded one.
func (db *DB) CardHistory(ctx context.Context, userID int64) ([]domain.CardHistoryEntry, error) {
	rows, err := db.q.Query(ctx, `
		SELECT h.id, h.kind, h.amount, h.reason, h.title, h.created,
		       h.peer_id, h.peer_name, h.peer_username
		FROM (
			SELECT t.id, 'ton'::text AS kind, t.amount, t.reason,
			       t.asset AS title,
			       (extract(epoch FROM t.created_at) * 1000)::bigint AS created,
			       COALESCE(p.id, 0)::bigint AS peer_id,
			       COALESCE(NULLIF(TRIM(p.first_name || ' ' || p.last_name), ''), '')::text AS peer_name,
			       COALESCE(p.username, '')::text AS peer_username
			FROM (SELECT id, amount, reason, asset, created_at
			      FROM respegram_balance_transactions
			      WHERE user_id = $1 AND currency = 'TON'
			      ORDER BY id DESC LIMIT 50) t
			LEFT JOIN LATERAL (
				SELECT u.id, u.first_name, u.last_name, u.username
				FROM users u
				WHERE u.deleted_at IS NULL AND t.reason IN ('card_send', 'card_receive')
				  AND (
					lower(u.username) = lower(split_part(t.asset, '@', 2))
					OR EXISTS (SELECT 1 FROM peer_usernames pn
					           WHERE pn.peer_type = 'user' AND pn.peer_id = u.id
					             AND pn.active AND pn.username_lower = lower(split_part(t.asset, '@', 2)))
					OR EXISTS (SELECT 1 FROM collectible_usernames cn
					           WHERE cn.owner_peer_type = 'user' AND cn.owner_peer_id = u.id
					             AND cn.status <> 'burned'
					             AND cn.username_lower = lower(split_part(t.asset, '@', 2)))
				  )
				LIMIT 1
			) p ON TRUE
			UNION ALL
			SELECT s.id, 'stars'::text, s.amount, s.reason, s.title,
			       s.date::bigint * 1000, COALESCE(p.id, 0),
			       COALESCE(NULLIF(TRIM(p.first_name || ' ' || p.last_name), ''), ''),
			       COALESCE(p.username, '')
			FROM (SELECT id, amount, reason, title, date, peer_type, peer_id
			      FROM stars_transactions WHERE user_id = $1
			      ORDER BY id DESC LIMIT 50) s
			LEFT JOIN users p ON s.peer_type = 'user' AND s.peer_id = p.id
		) h
		ORDER BY h.created DESC, h.id DESC LIMIT 50`, userID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := make([]domain.CardHistoryEntry, 0)
	for rows.Next() {
		var entry domain.CardHistoryEntry
		if err := rows.Scan(&entry.ID, &entry.Kind, &entry.Amount, &entry.Reason,
			&entry.Title, &entry.Created, &entry.PeerID, &entry.PeerName, &entry.PeerUsername); err != nil {
			return nil, wrap(err)
		}
		out = append(out, entry)
	}
	return out, wrap(rows.Err())
}

package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

var ErrOutlet = errors.New("Outlet tidak ditemukan atau tidak aktif")

func normalizeOutletIDs(values []uint64) ([]uint64, error) {
	if len(values) > 200 {
		return nil, ErrInvalid
	}
	seen := map[uint64]bool{}
	ids := []uint64{}
	for _, id := range values {
		if id == 0 {
			return nil, ErrInvalid
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}
func (r *Repository) attachOutlets(ctx context.Context, items []User) error {
	if len(items) == 0 {
		return nil
	}
	args := make([]any, len(items))
	positions := map[uint64]int{}
	for index := range items {
		items[index].Outlets = []StaffOutlet{}
		args[index] = items[index].ID
		positions[items[index].ID] = index
	}
	marks := strings.TrimSuffix(strings.Repeat("?,", len(items)), ",")
	rows, err := r.db.QueryContext(ctx, "SELECT om.user_id,o.id,o.name,o.is_active,om.is_hrd FROM outlet_members om JOIN outlets o ON o.id=om.outlet_id WHERE om.user_id IN ("+marks+") ORDER BY om.user_id,o.name,o.id", args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var userID uint64
		var outlet StaffOutlet
		if err = rows.Scan(&userID, &outlet.ID, &outlet.Name, &outlet.Active, &outlet.HRD); err != nil {
			return err
		}
		if index, found := positions[userID]; found {
			items[index].Outlets = append(items[index].Outlets, outlet)
		}
	}
	return rows.Err()
}

// Call after locking/inserting the user. Outlet membership operations use the
// same user-first lock order, so a staff edit cannot overwrite a concurrent assignment.
func syncUserOutlets(ctx context.Context, tx *sql.Tx, user, actor uint64, values []uint64) error {
	ids, err := normalizeOutletIDs(values)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "SELECT outlet_id FROM outlet_members WHERE user_id=?", user)
	if err != nil {
		return err
	}
	current := map[uint64]bool{}
	for rows.Next() {
		var id uint64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		current[id] = true
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	selected := map[uint64]bool{}
	locks := map[uint64]bool{}
	for id := range current {
		locks[id] = true
	}
	for _, id := range ids {
		selected[id] = true
		locks[id] = true
	}
	ordered := make([]uint64, 0, len(locks))
	for id := range locks {
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	for _, id := range ordered {
		var active bool
		err = tx.QueryRowContext(ctx, "SELECT is_active FROM outlets WHERE id=? FOR UPDATE", id).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrOutlet
		}
		if err != nil {
			return err
		}
		if selected[id] && !current[id] && !active {
			return ErrOutlet
		}
	}
	for _, id := range ordered {
		if current[id] && !selected[id] {
			if _, err = tx.ExecContext(ctx, "DELETE FROM outlet_members WHERE outlet_id=? AND user_id=?", id, user); err != nil {
				return err
			}
		}
	}
	for _, id := range ids {
		if current[id] {
			continue
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO outlet_members(outlet_id,user_id,is_hrd) VALUES(?,?,0)", id, user); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO audit_logs(actor_user_id,action,entity_type,entity_id,metadata) VALUES(?,'users.outlets','User',?,JSON_OBJECT('outlet_ids',JSON_EXTRACT(?, '$')))", actor, user, string(raw))
	return err
}

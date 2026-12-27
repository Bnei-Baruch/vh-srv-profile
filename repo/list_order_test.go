package repo

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A list ordered by a timestamp alone has ties (one bulk UPDATE stamps every
// row with the same now()), and LIMIT/OFFSET pages over ties can repeat or
// skip rows. The users list breaks them by user_id in the same direction.
func Test_buildAndGetWhereUserQuery_BreaksTiesByUserID(t *testing.T) {
	user := func(updatedAt, createdAt string) string {
		_, orderBy, _ := buildAndGetWhereUserQuery("", "", "", "", "", "", "", "", "", "", "",
			updatedAt, createdAt, "", "", "", "", "", "", "", false, AND_CLAUSE)
		return orderBy
	}
	assert.Equal(t, " ORDER BY updated_at desc, users.user_id desc", user("desc", ""))
	assert.Equal(t, " ORDER BY created_at asc, users.user_id asc", user("", "asc"))
	assert.Equal(t, " ORDER BY user_id", user("", ""))
}

// The membership invalidator pages through expired memberships 1000 at a time.
// Without an ORDER BY the pages could overlap or miss rows; walking them must
// return every expired membership once, in id order.
func Test_GetExpiredMemberships_PagesInIDOrder(t *testing.T) {
	db := newTestProfileDBIsolated(t)
	ctx := testContext()

	_, err := db.Exec(ctx, `INSERT INTO users (keycloak_id, first_name_vernacular, last_name_vernacular, primary_email)
		SELECT 'kc-exp-' || n, 'f', 'l', 'exp' || n || '@test.test' FROM generate_series(1, 11) AS n`)
	require.NoError(t, err)
	// Reverse insertion order, so physical order is not id order.
	_, err = db.Exec(ctx, `INSERT INTO membership (user_id, active, type, expiry)
		SELECT user_id, true, 'mb', now() - interval '1 day' FROM users
		WHERE keycloak_id LIKE 'kc-exp-%' ORDER BY keycloak_id DESC`)
	require.NoError(t, err)
	_, err = db.Exec(ctx, `UPDATE membership SET updated_at = now() WHERE id % 2 = 0`)
	require.NoError(t, err)

	var want []int
	rows, err := db.Query(ctx, `SELECT id FROM membership
		WHERE active AND expiry IS NOT NULL AND expiry < now() ORDER BY id`)
	require.NoError(t, err)
	for rows.Next() {
		var id int
		require.NoError(t, rows.Scan(&id))
		want = append(want, id)
	}
	require.NoError(t, rows.Err())
	require.Len(t, want, 11)

	var got []int
	for skip := 0; skip < 15; skip += 4 {
		page, err := db.GetExpiredMemberships(ctx, skip, 4)
		require.NoError(t, err)
		for _, m := range page {
			got = append(got, *m.ID)
		}
	}
	assert.Equal(t, want, got)
}

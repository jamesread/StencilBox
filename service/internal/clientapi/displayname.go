package clientapi

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect"
	pb "github.com/jamesread/StencilBox/gen/StencilBox/clientapi/v1"
	log "github.com/sirupsen/logrus"
)

// MaxDisplayNameLength is the most characters a display name may have.
const MaxDisplayNameLength = 64

// normalizeDisplayName trims a display name and checks it: at most MaxDisplayNameLength
// characters and no control characters. "" (after trimming) clears it.
func normalizeDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if !utf8.ValidString(name) {
		return "", errors.New("display name must be valid text")
	}
	if utf8.RuneCountInString(name) > MaxDisplayNameLength {
		return "", fmt.Errorf("display name must be at most %d characters", MaxDisplayNameLength)
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", errors.New("display name must not contain control characters")
	}
	return name, nil
}

// SetDisplayName saves the caller's own display name, shown in the header instead of the username.
func (c *ClientApi) SetDisplayName(ctx context.Context, req *connect.Request[pb.SetDisplayNameRequest]) (*connect.Response[pb.SetDisplayNameResponse], error) {
	_, au, err := c.iamAuthed(ctx)
	if err != nil {
		return nil, err
	}
	name, err := normalizeDisplayName(req.Msg.GetDisplayName())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	var value any // NULL clears it
	if name != "" {
		value = name
	}
	if _, err := c.iamDB.ExecContext(ctx, `UPDATE user_accounts SET display_name = ? WHERE id = ?`, value, au.User.ID); err != nil {
		return nil, internalErr("save display name", err)
	}
	return connect.NewResponse(&pb.SetDisplayNameResponse{DisplayName: name}), nil
}

// displayNameOf returns a user's display name, or "" when it is unset or cannot be read (the
// header then shows the username, so a failure here must not fail the request).
func (c *ClientApi) displayNameOf(ctx context.Context, userID int) string {
	if c.iamDB == nil || userID <= 0 {
		return ""
	}
	var name sql.NullString
	err := c.iamDB.QueryRowContext(ctx, `SELECT display_name FROM user_accounts WHERE id = ?`, userID).Scan(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		log.WithError(err).Warn("Could not read display name")
	}
	return name.String
}

// displayNames maps user IDs to their display names, for users that have one. It returns an
// empty map without a database or when the names cannot be read: callers fall back to usernames.
func (c *ClientApi) displayNames(ctx context.Context) map[int]string {
	out := map[int]string{}
	c.scanDisplayNames(ctx, `SELECT id, display_name FROM user_accounts WHERE display_name IS NOT NULL AND display_name <> ''`, func(rows *sql.Rows) error {
		var id int
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return err
		}
		out[id] = name
		return nil
	})
	return out
}

// displayNamesByUsername is displayNames keyed by username, for records that store a username.
func (c *ClientApi) displayNamesByUsername(ctx context.Context) map[string]string {
	out := map[string]string{}
	c.scanDisplayNames(ctx, `SELECT username, display_name FROM user_accounts WHERE display_name IS NOT NULL AND display_name <> ''`, func(rows *sql.Rows) error {
		var username, name string
		if err := rows.Scan(&username, &name); err != nil {
			return err
		}
		out[username] = name
		return nil
	})
	return out
}

// scanDisplayNames runs query and calls scan for each row, logging (not returning) failures.
func (c *ClientApi) scanDisplayNames(ctx context.Context, query string, scan func(*sql.Rows) error) {
	if c.iamDB == nil {
		return
	}
	rows, err := c.iamDB.QueryContext(ctx, query)
	if err == nil {
		err = scanRows(rows, scan)
	}
	if err != nil {
		log.WithError(err).Warn("Could not read display names")
	}
}

// scanRows calls scan for each row, then closes rows.
func scanRows(rows *sql.Rows, scan func(*sql.Rows) error) error {
	for rows.Next() {
		if err := scan(rows); err != nil {
			return errors.Join(err, rows.Close())
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

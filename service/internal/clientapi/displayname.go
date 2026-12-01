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

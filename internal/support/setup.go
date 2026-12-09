package support

// The one-time setup form for standalone installs: with no platform and no
// administrator yet, the console creates the first organization and
// administrator. A request made on the server itself needs nothing more; any
// other request needs the setup code that every replica prints in its log.
// See docs/zero-config.md.

import (
	"context"
	"crypto/subtle"
	"net"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

type localRequestKey struct{}

// SetupState tells the console whether to offer the setup form.
type SetupState struct {
	Available bool `json:"available"`
	// CodeRequired asks for the setup code printed in the server log.
	CodeRequired bool `json:"code_required,omitempty"`
}

// SetupRequest creates the first organization and its administrator.
type SetupRequest struct {
	Name     string `json:"name" maxLength:"160"`
	Slug     string `json:"slug" maxLength:"63"`
	Login    string `json:"login" maxLength:"64"`
	Password string `json:"password" maxLength:"256"`
	// Code is the setup code from the server log; not needed on the server itself.
	Code string `json:"code,omitempty" maxLength:"12"`
}

// PrepareSetup returns the setup code to print at start-up, or "" once an
// administrator exists or a platform manages staff.
func (s *Service) PrepareSetup(ctx context.Context) (string, error) {
	if s.platform != nil {
		return "", nil
	}
	var admin bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM actors WHERE is_admin)`).Scan(&admin); err != nil {
		return "", err
	}
	if admin {
		_, err := s.db.ExecContext(ctx, `DELETE FROM setup_codes`)
		return "", err
	}
	if _, err := s.db.ExecContext(ctx, `INSERT IGNORE INTO setup_codes (id, code) VALUES (1, ?)`, setupCode()); err != nil {
		return "", err
	}
	var code string
	err := s.db.QueryRowContext(ctx, `SELECT code FROM setup_codes WHERE id = 1`).Scan(&code)
	return code, err
}

// setupCode is 12 characters without look-alikes, about 60 bits.
func setupCode() string {
	const alphabet = "ABCDEFGHJKMNPQRSTVWXYZ23456789"
	var code strings.Builder
	for _, b := range randBytes(12) {
		code.WriteByte(alphabet[int(b)%len(alphabet)])
	}
	return code.String()
}

// localRequest is true for a direct connection from the server itself. Any
// forwarding header means a proxy is in between, so the request is not local.
func localRequest(remote string, header func(string) string) bool {
	for _, name := range []string{"X-Forwarded-For", "Forwarded", "X-Real-IP"} {
		if header(name) != "" {
			return false
		}
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Service) registerSetup(api huma.API) {
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		switch ctx.Operation().OperationID {
		case "getSetup", "setupFirstAdmin":
			local := localRequest(ctx.RemoteAddr(), ctx.Header)
			next(huma.WithContext(ctx, context.WithValue(ctx.Context(), localRequestKey{}, local)))
		default:
			next(ctx)
		}
	})
	huma.Register(api, huma.Operation{Method: http.MethodGet, Path: "/v1/setup", OperationID: "getSetup"},
		func(ctx context.Context, _ *struct{}) (*response[SetupState], error) {
			available, err := s.setupAvailable(ctx)
			local, _ := ctx.Value(localRequestKey{}).(bool)
			return respond(SetupState{Available: available, CodeRequired: available && !local}, err)
		})
	huma.Register(api, huma.Operation{Method: http.MethodPost, Path: "/v1/setup", OperationID: "setupFirstAdmin",
		MaxBodyBytes: 2048, Errors: []int{400, 403, 409, 429}},
		func(ctx context.Context, in *struct{ Body SetupRequest }) (*response[Session], error) {
			return respond(s.setupFirstAdmin(ctx, in.Body))
		})
}

func (s *Service) setupAvailable(ctx context.Context) (bool, error) {
	if s.platform != nil {
		return false, nil
	}
	var exists bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM actors WHERE is_admin)`).Scan(&exists)
	return !exists, err
}

func (s *Service) setupFirstAdmin(ctx context.Context, in SetupRequest) (Session, error) {
	// A named lock makes two simultaneous submissions create one administrator.
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return Session{}, err
	}
	defer conn.Close()
	var locked int
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK('7link-im.setup', 10)`).Scan(&locked); err != nil {
		return Session{}, err
	}
	if locked != 1 {
		return Session{}, ErrConflict
	}
	defer conn.ExecContext(context.WithoutCancel(ctx), `SELECT RELEASE_LOCK('7link-im.setup')`)
	available, err := s.setupAvailable(ctx)
	if err != nil {
		return Session{}, err
	}
	if !available {
		return Session{}, ErrForbidden
	}
	if local, _ := ctx.Value(localRequestKey{}).(bool); !local {
		var code string
		err := s.db.QueryRowContext(ctx, `SELECT code FROM setup_codes WHERE id = 1`).Scan(&code)
		supplied := strings.ToUpper(strings.TrimSpace(in.Code))
		if err != nil || code == "" || subtle.ConstantTimeCompare([]byte(supplied), []byte(code)) != 1 {
			return Session{}, ErrForbidden
		}
	}
	if err := s.BootstrapAdmin(ctx, in.Slug, in.Name, in.Login, in.Password); err != nil {
		return Session{}, err
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM setup_codes`); err != nil {
		return Session{}, err
	}
	return s.loginStaff(ctx, in.Slug, in.Login, in.Password)
}

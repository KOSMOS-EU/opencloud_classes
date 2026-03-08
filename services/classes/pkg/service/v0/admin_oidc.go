package svc

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/render"
	"github.com/nuTechnologies/opencloud_classes/pkg/auth"
)

const (
	adminSessionCookie = "classes_admin_session"
	adminSessionMaxAge = 8 * time.Hour
)

// AdminSession represents an authenticated admin session.
type AdminSession struct {
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	Groups      []string  `json:"groups"`
	OIDCToken   string    `json:"oidc_token"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// OIDCState represents the encrypted state passed through OIDC flow.
type OIDCState struct {
	Nonce     string `json:"n"`
	ReturnURL string `json:"r"`
	Timestamp int64  `json:"t"`
}

// OIDCTokenResponse represents the token endpoint response.
type OIDCTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	IDToken      string `json:"id_token,omitempty"`
}

// GraphMeResponse represents the Graph API /me response.
type GraphMeResponse struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Mail        string `json:"mail"`
	MemberOf    []struct {
		DisplayName string `json:"displayName"`
		ID          string `json:"id"`
	} `json:"memberOf"`
}

// AdminLogin initiates the OIDC login flow or shows token login form.
func (s *classesService) AdminLogin(w http.ResponseWriter, r *http.Request) {
	// If OIDC not configured, show token login form
	if s.config.OIDC.Issuer == "" || s.config.OIDC.ClientID == "" {
		s.renderTokenLoginForm(w, r, "")
		return
	}

	// Generate state with return URL
	returnURL := r.URL.Query().Get("return")
	if returnURL == "" {
		returnURL = "/portal/admin"
	}

	state := OIDCState{
		Nonce:     generateNonce(),
		ReturnURL: returnURL,
		Timestamp: time.Now().Unix(),
	}

	encryptedState, err := s.encryptState(state)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin OIDC: failed to encrypt state")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "internal error"})
		return
	}

	// Build authorization URL
	authURL := fmt.Sprintf("%s/signin/v1/identifier/_/authorize?%s",
		s.config.OIDC.Issuer,
		url.Values{
			"response_type": {"code"},
			"client_id":     {s.config.OIDC.ClientID},
			"redirect_uri":  {s.config.OIDC.RedirectURL},
			"scope":         {"openid profile email"},
			"state":         {encryptedState},
		}.Encode(),
	)

	s.logger.Debug().Str("url", authURL).Msg("admin OIDC: redirecting to authorization")
	http.Redirect(w, r, authURL, http.StatusFound)
}

// AdminCallback handles the OIDC callback after authentication.
func (s *classesService) AdminCallback(w http.ResponseWriter, r *http.Request) {
	// Check for errors from OIDC provider
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		errDesc := r.URL.Query().Get("error_description")
		s.logger.Warn().Str("error", errParam).Str("description", errDesc).Msg("admin OIDC: provider error")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", errDesc)
		return
	}

	// Get authorization code
	code := r.URL.Query().Get("code")
	if code == "" {
		s.logger.Warn().Msg("admin OIDC: missing authorization code")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Kein Autorisierungscode erhalten")
		return
	}

	// Decrypt and validate state
	encryptedState := r.URL.Query().Get("state")
	state, err := s.decryptState(encryptedState)
	if err != nil {
		s.logger.Warn().Err(err).Msg("admin OIDC: invalid state")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Ungültiger State-Parameter")
		return
	}

	// Check state age (max 10 minutes)
	if time.Since(time.Unix(state.Timestamp, 0)) > 10*time.Minute {
		s.logger.Warn().Msg("admin OIDC: state expired")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Anmeldeversuch abgelaufen")
		return
	}

	// Exchange code for tokens
	tokens, err := s.exchangeCode(r.Context(), code)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin OIDC: token exchange failed")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Token-Austausch fehlgeschlagen")
		return
	}

	// Get user info and groups from Graph API
	userInfo, err := s.getUserInfo(r.Context(), tokens.AccessToken)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin OIDC: failed to get user info")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Benutzerinformationen nicht abrufbar")
		return
	}

	// Extract groups
	var groups []string
	for _, g := range userInfo.MemberOf {
		groups = append(groups, g.DisplayName)
	}

	// Check admin group membership
	isAdmin := false
	adminGroup := s.config.API.AdminGroup
	for _, g := range groups {
		if g == adminGroup {
			isAdmin = true
			break
		}
	}

	if !isAdmin {
		s.logger.Warn().
			Str("user", userInfo.Mail).
			Str("required_group", adminGroup).
			Strs("user_groups", groups).
			Msg("admin OIDC: user not in admin group")
		s.renderAdminError(w, r, "Zugriff verweigert",
			fmt.Sprintf("Sie sind nicht Mitglied der Gruppe '%s'", adminGroup))
		return
	}

	// Create session
	session := AdminSession{
		Username:    userInfo.Mail,
		Email:       userInfo.Mail,
		DisplayName: userInfo.DisplayName,
		Groups:      groups,
		OIDCToken:   tokens.AccessToken,
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(adminSessionMaxAge),
	}

	// Encrypt and set session cookie
	sessionData, err := s.encryptSession(session)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin OIDC: failed to encrypt session")
		s.renderAdminError(w, r, "Anmeldung fehlgeschlagen", "Session konnte nicht erstellt werden")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    sessionData,
		Path:     "/",
		MaxAge:   int(adminSessionMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})

	s.logger.Info().
		Str("user", userInfo.Mail).
		Str("group", adminGroup).
		Msg("admin OIDC: login successful")

	// Redirect to return URL
	http.Redirect(w, r, state.ReturnURL, http.StatusFound)
}

// AdminLogout clears the admin session.
func (s *classesService) AdminLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})

	http.Redirect(w, r, "/portal", http.StatusFound)
}

// AdminDashboard renders the admin dashboard page.
func (s *classesService) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	session := s.getAdminSession(r)
	if session == nil {
		http.Redirect(w, r, "/portal/admin/login", http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Classes Admin</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: system-ui, -apple-system, sans-serif; background: #f5f5f5; min-height: 100vh; }
        .header { background: #1976d2; color: white; padding: 1rem 2rem; display: flex; justify-content: space-between; align-items: center; }
        .header h1 { font-size: 1.5rem; }
        .user-info { display: flex; align-items: center; gap: 1rem; }
        .user-info span { opacity: 0.9; }
        .logout-btn { background: rgba(255,255,255,0.2); border: none; color: white; padding: 0.5rem 1rem; border-radius: 4px; cursor: pointer; }
        .logout-btn:hover { background: rgba(255,255,255,0.3); }
        .container { max-width: 1200px; margin: 2rem auto; padding: 0 1rem; }
        .card { background: white; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); margin-bottom: 1rem; }
        .card-header { padding: 1rem 1.5rem; border-bottom: 1px solid #eee; font-weight: 600; }
        .card-body { padding: 1.5rem; }
        table { width: 100%%; border-collapse: collapse; }
        th, td { text-align: left; padding: 0.75rem; border-bottom: 1px solid #eee; }
        th { background: #f9f9f9; font-weight: 600; }
        .btn { padding: 0.5rem 1rem; border: none; border-radius: 4px; cursor: pointer; font-size: 0.875rem; }
        .btn-danger { background: #d32f2f; color: white; }
        .btn-danger:hover { background: #b71c1c; }
        .btn-primary { background: #1976d2; color: white; }
        .btn-primary:hover { background: #1565c0; }
        .loading { color: #666; font-style: italic; }
        .error { color: #d32f2f; }
        .tabs { display: flex; gap: 0.5rem; margin-bottom: 1rem; }
        .tab { padding: 0.75rem 1.5rem; background: #e0e0e0; border: none; border-radius: 4px 4px 0 0; cursor: pointer; }
        .tab.active { background: white; }
        .modal { display: none; position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.5); align-items: center; justify-content: center; }
        .modal.show { display: flex; }
        .modal-content { background: white; padding: 2rem; border-radius: 8px; min-width: 400px; }
        .form-group { margin-bottom: 1rem; }
        .form-group label { display: block; margin-bottom: 0.5rem; font-weight: 500; }
        .form-group input { width: 100%%; padding: 0.5rem; border: 1px solid #ccc; border-radius: 4px; }
    </style>
</head>
<body>
    <div class="header">
        <h1>Classes Admin</h1>
        <div class="user-info">
            <span>%s</span>
            <a href="/portal/admin/logout" class="logout-btn">Abmelden</a>
        </div>
    </div>
    <div class="container">
        <div class="tabs">
            <button class="tab active" onclick="showTab('students')">Schüler</button>
            <button class="tab" onclick="showTab('distributions')">Verteilungen</button>
        </div>

        <div id="students-tab" class="card">
            <div class="card-header">Schüler</div>
            <div class="card-body">
                <div id="students-list" class="loading">Laden...</div>
            </div>
        </div>

        <div id="distributions-tab" class="card" style="display:none;">
            <div class="card-header">Verteilungen</div>
            <div class="card-body">
                <div id="distributions-list" class="loading">Laden...</div>
            </div>
        </div>
    </div>

    <div id="password-modal" class="modal">
        <div class="modal-content">
            <h3>Passwort setzen</h3>
            <form id="password-form">
                <div class="form-group">
                    <label>Schüler-ID</label>
                    <input type="text" id="pw-student-id" readonly>
                </div>
                <div class="form-group">
                    <label>Neues Passwort</label>
                    <input type="text" id="pw-password" required>
                </div>
                <div style="display: flex; gap: 1rem; justify-content: flex-end;">
                    <button type="button" class="btn" onclick="closeModal()">Abbrechen</button>
                    <button type="submit" class="btn btn-primary">Speichern</button>
                </div>
            </form>
        </div>
    </div>

    <script>
        const API_BASE = '/portal/admin/api';

        async function loadStudents() {
            try {
                const resp = await fetch(API_BASE + '/students');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderStudents(data.students || []);
            } catch (e) {
                document.getElementById('students-list').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        async function loadDistributions() {
            try {
                const resp = await fetch(API_BASE + '/distributions');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderDistributions(data.distributions || []);
            } catch (e) {
                document.getElementById('distributions-list').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        function renderStudents(students) {
            if (students.length === 0) {
                document.getElementById('students-list').innerHTML = '<p>Keine Schüler vorhanden.</p>';
                return;
            }
            let html = '<table><thead><tr><th>ID</th><th>Erstellt</th><th>Aktionen</th></tr></thead><tbody>';
            students.forEach(s => {
                html += '<tr><td>' + s.id + '</td><td>' + new Date(s.created_at).toLocaleString('de-DE') + '</td>';
                html += '<td><button class="btn btn-primary" onclick="showPasswordModal(\'' + s.id + '\')">Passwort</button> ';
                html += '<button class="btn btn-danger" onclick="deleteStudent(\'' + s.id + '\')">Löschen</button></td></tr>';
            });
            html += '</tbody></table>';
            document.getElementById('students-list').innerHTML = html;
        }

        function renderDistributions(distributions) {
            if (distributions.length === 0) {
                document.getElementById('distributions-list').innerHTML = '<p>Keine Verteilungen vorhanden.</p>';
                return;
            }
            let html = '<table><thead><tr><th>ID</th><th>Name</th><th>Klasse</th><th>Lehrer</th><th>Shares</th><th>Erstellt</th></tr></thead><tbody>';
            distributions.forEach(d => {
                html += '<tr><td>' + d.id.substring(0,8) + '...</td><td>' + (d.name || '-') + '</td>';
                html += '<td>' + d.class_id + '</td><td>' + d.instructor_id + '</td>';
                html += '<td>' + (d.share_count || 0) + '</td>';
                html += '<td>' + new Date(d.created_at).toLocaleString('de-DE') + '</td></tr>';
            });
            html += '</tbody></table>';
            document.getElementById('distributions-list').innerHTML = html;
        }

        async function deleteStudent(id) {
            if (!confirm('Schüler "' + id + '" wirklich löschen?')) return;
            try {
                const resp = await fetch(API_BASE + '/students/' + encodeURIComponent(id), { method: 'DELETE' });
                if (!resp.ok) throw new Error('Fehler beim Löschen');
                loadStudents();
            } catch (e) {
                alert(e.message);
            }
        }

        function showPasswordModal(id) {
            document.getElementById('pw-student-id').value = id;
            document.getElementById('pw-password').value = '';
            document.getElementById('password-modal').classList.add('show');
        }

        function closeModal() {
            document.getElementById('password-modal').classList.remove('show');
        }

        document.getElementById('password-form').onsubmit = async (e) => {
            e.preventDefault();
            const studentId = document.getElementById('pw-student-id').value;
            const password = document.getElementById('pw-password').value;
            try {
                const resp = await fetch(API_BASE + '/set-password', {
                    method: 'POST',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ student_id: studentId, password: password })
                });
                if (!resp.ok) throw new Error('Fehler beim Setzen des Passworts');
                closeModal();
                alert('Passwort gesetzt');
            } catch (e) {
                alert(e.message);
            }
        };

        function showTab(tab) {
            document.querySelectorAll('.tab').forEach(t => t.classList.remove('active'));
            document.querySelector('.tab[onclick*="' + tab + '"]').classList.add('active');
            document.getElementById('students-tab').style.display = tab === 'students' ? 'block' : 'none';
            document.getElementById('distributions-tab').style.display = tab === 'distributions' ? 'block' : 'none';
        }

        loadStudents();
        loadDistributions();
    </script>
</body>
</html>`, session.DisplayName)

	w.Write([]byte(html))
}

// AdminUserInfo returns the current admin user info.
func (s *classesService) AdminUserInfo(w http.ResponseWriter, r *http.Request) {
	session := s.getAdminSession(r)
	if session == nil {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "not authenticated"})
		return
	}

	render.JSON(w, r, map[string]interface{}{
		"username":     session.Username,
		"email":        session.Email,
		"display_name": session.DisplayName,
		"groups":       session.Groups,
		"expires_at":   session.ExpiresAt,
	})
}

// adminSessionMiddleware validates admin session for protected routes.
func (s *classesService) adminSessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		session := s.getAdminSession(r)
		if session == nil {
			// Redirect to login
			returnURL := r.URL.Path
			if r.URL.RawQuery != "" {
				returnURL += "?" + r.URL.RawQuery
			}
			loginURL := "/portal/admin/login?return=" + url.QueryEscape(returnURL)
			http.Redirect(w, r, loginURL, http.StatusFound)
			return
		}

		// Check if session is expired
		if time.Now().After(session.ExpiresAt) {
			s.logger.Debug().Str("user", session.Username).Msg("admin session expired")
			http.SetCookie(w, &http.Cookie{
				Name:   adminSessionCookie,
				Value:  "",
				Path:   "/",
				MaxAge: -1,
			})
			http.Redirect(w, r, "/portal/admin/login", http.StatusFound)
			return
		}

		// Verify group membership is still valid (only for OIDC sessions, not token-auth)
		if session.OIDCToken != "" {
			isAdmin, err := auth.CheckGroupMembership(r.Context(), session.OIDCToken, s.config.PublicURL, s.config.API.AdminGroup)
			if err != nil {
				s.logger.Debug().Err(err).Msg("admin session: group check failed, allowing cached session")
				// Allow cached session if group check fails (e.g., network issue)
			} else if !isAdmin {
				s.logger.Warn().Str("user", session.Username).Msg("admin session: user no longer in admin group")
				http.SetCookie(w, &http.Cookie{
					Name:   adminSessionCookie,
					Value:  "",
					Path:   "/",
					MaxAge: -1,
				})
				s.renderAdminError(w, r, "Zugriff verweigert", "Sie sind nicht mehr Mitglied der Admin-Gruppe")
				return
			}
		}
		// Token-auth sessions (OIDCToken == "") are always allowed

		next.ServeHTTP(w, r)
	})
}

// getAdminSession extracts and validates the admin session from cookie.
func (s *classesService) getAdminSession(r *http.Request) *AdminSession {
	cookie, err := r.Cookie(adminSessionCookie)
	if err != nil {
		return nil
	}

	session, err := s.decryptSession(cookie.Value)
	if err != nil {
		s.logger.Debug().Err(err).Msg("admin session: decrypt failed")
		return nil
	}

	return session
}

// exchangeCode exchanges authorization code for tokens.
func (s *classesService) exchangeCode(ctx context.Context, code string) (*OIDCTokenResponse, error) {
	tokenURL := s.config.OIDC.Issuer + "/konnect/v1/token"

	data := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.config.OIDC.RedirectURL},
		"client_id":     {s.config.OIDC.ClientID},
		"client_secret": {s.config.OIDC.ClientSecret},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token endpoint returned %d: %s", resp.StatusCode, string(body))
	}

	var tokens OIDCTokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokens); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &tokens, nil
}

// getUserInfo fetches user info and groups from Graph API.
func (s *classesService) getUserInfo(ctx context.Context, accessToken string) (*GraphMeResponse, error) {
	url := s.config.PublicURL + "/graph/v1.0/me?$expand=memberOf"

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("graph request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("graph API returned %d: %s", resp.StatusCode, string(body))
	}

	var userInfo GraphMeResponse
	if err := json.NewDecoder(resp.Body).Decode(&userInfo); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &userInfo, nil
}

// renderAdminError renders an error page for admin auth failures.
func (s *classesService) renderAdminError(w http.ResponseWriter, r *http.Request, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusForbidden)

	// Show token login link if admin token is configured
	tokenLoginLink := ""
	if s.config.Admin.Token != "" {
		tokenLoginLink = ` | <a href="/portal/admin/token-login">Mit Token anmelden</a>`
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>%s - Classes Admin</title>
    <style>
        body { font-family: system-ui, sans-serif; display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; background: #f5f5f5; }
        .error-box { background: white; padding: 2rem; border-radius: 8px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); text-align: center; max-width: 400px; }
        h1 { color: #d32f2f; margin-top: 0; }
        p { color: #666; }
        a { color: #1976d2; text-decoration: none; }
        a:hover { text-decoration: underline; }
    </style>
</head>
<body>
    <div class="error-box">
        <h1>%s</h1>
        <p>%s</p>
        <p><a href="/portal/admin/login">Erneut anmelden</a>%s | <a href="/portal">Zurück zum Portal</a></p>
    </div>
</body>
</html>`, title, title, message, tokenLoginLink)

	w.Write([]byte(html))
}

// renderTokenLoginForm renders the token login form.
func (s *classesService) renderTokenLoginForm(w http.ResponseWriter, r *http.Request, errorMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	errorHTML := ""
	if errorMsg != "" {
		errorHTML = fmt.Sprintf(`<div class="error">%s</div>`, errorMsg)
	}

	oidcLink := ""
	if s.config.OIDC.Issuer != "" && s.config.OIDC.ClientID != "" {
		oidcLink = `<p style="margin-top: 1rem;"><a href="/portal/admin/login">Mit OpenCloud anmelden</a></p>`
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Admin Login - Classes</title>
    <style>
        body { font-family: system-ui, sans-serif; display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; background: #f5f5f5; }
        .login-box { background: white; padding: 2rem; border-radius: 8px; box-shadow: 0 2px 10px rgba(0,0,0,0.1); width: 100%%; max-width: 400px; }
        h1 { margin-top: 0; color: #333; text-align: center; }
        .form-group { margin-bottom: 1rem; }
        .form-group label { display: block; margin-bottom: 0.5rem; font-weight: 500; }
        .form-group input { width: 100%%; padding: 0.75rem; border: 1px solid #ccc; border-radius: 4px; font-size: 1rem; box-sizing: border-box; }
        .btn { width: 100%%; padding: 0.75rem; background: #1976d2; color: white; border: none; border-radius: 4px; font-size: 1rem; cursor: pointer; }
        .btn:hover { background: #1565c0; }
        .error { background: #ffebee; color: #c62828; padding: 0.75rem; border-radius: 4px; margin-bottom: 1rem; }
        a { color: #1976d2; text-decoration: none; }
        a:hover { text-decoration: underline; }
        p { text-align: center; color: #666; }
    </style>
</head>
<body>
    <div class="login-box">
        <h1>Classes Admin</h1>
        %s
        <form method="POST" action="/portal/admin/token-login">
            <div class="form-group">
                <label for="token">Admin-Token</label>
                <input type="password" id="token" name="token" required placeholder="Admin-Token eingeben">
            </div>
            <button type="submit" class="btn">Anmelden</button>
        </form>
        %s
        <p style="margin-top: 1rem;"><a href="/portal">Zurück zum Portal</a></p>
    </div>
</body>
</html>`, errorHTML, oidcLink)

	w.Write([]byte(html))
}

// AdminTokenLogin handles token-based admin authentication.
func (s *classesService) AdminTokenLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == "GET" {
		s.renderTokenLoginForm(w, r, "")
		return
	}

	// POST: validate token
	if err := r.ParseForm(); err != nil {
		s.renderTokenLoginForm(w, r, "Ungültige Anfrage")
		return
	}

	token := r.FormValue("token")
	if token == "" {
		s.renderTokenLoginForm(w, r, "Token erforderlich")
		return
	}

	// Check admin token
	if s.config.Admin.Token == "" {
		s.renderTokenLoginForm(w, r, "Token-Authentifizierung nicht konfiguriert")
		return
	}

	if token != s.config.Admin.Token {
		s.logger.Warn().Msg("admin token login: invalid token")
		s.renderTokenLoginForm(w, r, "Ungültiges Token")
		return
	}

	// Create session for token auth
	session := AdminSession{
		Username:    "admin",
		Email:       "admin@token-auth",
		DisplayName: "Administrator (Token)",
		Groups:      []string{"token-auth"},
		OIDCToken:   "", // No OIDC token for token auth
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(adminSessionMaxAge),
	}

	sessionData, err := s.encryptSession(session)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin token login: failed to encrypt session")
		s.renderTokenLoginForm(w, r, "Sitzung konnte nicht erstellt werden")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    sessionData,
		Path:     "/",
		MaxAge:   int(adminSessionMaxAge.Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})

	s.logger.Info().Msg("admin token login: access granted")
	http.Redirect(w, r, "/portal/admin/", http.StatusFound)
}

// Encryption helpers

func (s *classesService) deriveKey() []byte {
	hash := sha256.Sum256([]byte(s.config.OIDC.SessionSecret))
	return hash[:]
}

func (s *classesService) encryptState(state OIDCState) (string, error) {
	plaintext, err := json.Marshal(state)
	if err != nil {
		return "", err
	}
	return s.encrypt(plaintext)
}

func (s *classesService) decryptState(encrypted string) (*OIDCState, error) {
	plaintext, err := s.decrypt(encrypted)
	if err != nil {
		return nil, err
	}
	var state OIDCState
	if err := json.Unmarshal(plaintext, &state); err != nil {
		return nil, err
	}
	return &state, nil
}

func (s *classesService) encryptSession(session AdminSession) (string, error) {
	plaintext, err := json.Marshal(session)
	if err != nil {
		return "", err
	}
	return s.encrypt(plaintext)
}

func (s *classesService) decryptSession(encrypted string) (*AdminSession, error) {
	plaintext, err := s.decrypt(encrypted)
	if err != nil {
		return nil, err
	}
	var session AdminSession
	if err := json.Unmarshal(plaintext, &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func (s *classesService) encrypt(plaintext []byte) (string, error) {
	block, err := aes.NewCipher(s.deriveKey())
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.URLEncoding.EncodeToString(ciphertext), nil
}

func (s *classesService) decrypt(encrypted string) ([]byte, error) {
	ciphertext, err := base64.URLEncoding.DecodeString(encrypted)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(s.deriveKey())
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	if len(ciphertext) < gcm.NonceSize() {
		return nil, fmt.Errorf("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, nil)
}

func generateNonce() string {
	b := make([]byte, 16)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

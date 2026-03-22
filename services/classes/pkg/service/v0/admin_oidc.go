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

	"github.com/go-chi/chi/v5"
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

// AdminTokenLogin handles token-based admin authentication (fallback when OIDC not available).
func (s *classesService) AdminTokenLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		s.renderTokenLoginForm(w, r, "")
		return
	}

	// POST: validate token
	token := r.FormValue("token")
	if token == "" {
		s.renderTokenLoginForm(w, r, "Token ist erforderlich")
		return
	}

	// Check against configured admin token
	if s.config.Admin.Token == "" {
		s.renderTokenLoginForm(w, r, "Admin-Token nicht konfiguriert")
		return
	}

	if token != s.config.Admin.Token {
		s.logger.Warn().Msg("admin token login: invalid token")
		s.renderTokenLoginForm(w, r, "Ungültiges Token")
		return
	}

	// Create session for token-authenticated admin
	session := AdminSession{
		Username:    "admin",
		Email:       "admin@local",
		DisplayName: "Administrator (Token)",
		Groups:      []string{"admin"},
		OIDCToken:   "", // No OIDC token for token-based auth
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(adminSessionMaxAge),
	}

	sessionData, err := s.encryptSession(session)
	if err != nil {
		s.logger.Error().Err(err).Msg("admin token login: failed to encrypt session")
		s.renderTokenLoginForm(w, r, "Fehler beim Erstellen der Session")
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

	s.logger.Info().Msg("admin token login: successful")
	http.Redirect(w, r, "/portal/admin/", http.StatusFound)
}

// renderTokenLoginForm renders the token login form.
func (s *classesService) renderTokenLoginForm(w http.ResponseWriter, r *http.Request, errorMsg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	errorHTML := ""
	if errorMsg != "" {
		errorHTML = fmt.Sprintf(`<div class="error">%s</div>`, errorMsg)
	}

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Admin Login</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #f3f4f6; min-height: 100vh; display: flex; align-items: center; justify-content: center; }
        .login-card { background: #fbfcfe; padding: 40px; border-radius: 8px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); width: 100%%; max-width: 400px; }
        .login-card h1 { color: #20434f; margin-bottom: 8px; font-size: 24px; }
        .login-card p { color: #40484c; margin-bottom: 24px; }
        .form-group { margin-bottom: 16px; }
        .form-group label { display: block; font-size: 14px; font-weight: 500; margin-bottom: 6px; color: #191c1d; }
        .form-group input { width: 100%%; padding: 12px; border: 1px solid #bfc8cc; border-radius: 4px; font-size: 14px; }
        .form-group input:focus { outline: none; border-color: #00677f; }
        .btn { width: 100%%; padding: 12px; background: #00677f; color: #fff; border: none; border-radius: 4px; font-size: 16px; cursor: pointer; transition: background 0.2s; }
        .btn:hover { background: #005266; }
        .error { background: #fef2f2; color: #ba1a1a; padding: 12px; border-radius: 4px; margin-bottom: 16px; font-size: 14px; }
    </style>
</head>
<body>
    <div class="login-card">
        <h1>Admin Login</h1>
        <p>Bitte Admin-Token eingeben</p>
        %s
        <form method="POST" action="/portal/admin/token-login">
            <div class="form-group">
                <label for="token">Admin-Token</label>
                <input type="password" id="token" name="token" required placeholder="Token eingeben">
            </div>
            <button type="submit" class="btn">Anmelden</button>
        </form>
    </div>
</body>
</html>`, errorHTML)

	w.Write([]byte(html))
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
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #f3f4f6; color: #191c1d; min-height: 100vh; }
        .header { background: #20434f; color: #fff; padding: 24px 40px; display: flex; justify-content: space-between; align-items: center; }
        .header h1 { font-size: 24px; font-weight: 600; }
        .user-info { display: flex; align-items: center; gap: 16px; }
        .logout-btn { background: transparent; border: 1px solid #fff; color: #fff; padding: 8px 16px; border-radius: 4px; cursor: pointer; text-decoration: none; transition: all 0.2s; }
        .logout-btn:hover { background: #fff; color: #20434f; }
        .tabs { display: flex; background: #fbfcfe; border-bottom: 1px solid #bfc8cc; padding: 0 40px; }
        .tab { background: transparent; border: none; padding: 16px 24px; cursor: pointer; font-size: 16px; color: #40484c; border-bottom: 2px solid transparent; transition: all 0.2s; }
        .tab:hover { color: #00677f; }
        .tab.active { color: #00677f; border-bottom-color: #00677f; }
        .container { padding: 40px; }
        .card { background: #fbfcfe; border-radius: 8px; box-shadow: 0 2px 8px rgba(0,0,0,0.08); }
        .card-header { padding: 16px 24px; border-bottom: 1px solid #eceef0; font-weight: 600; color: #191c1d; }
        .card-body { padding: 0; }
        table { width: 100%%; border-collapse: collapse; }
        th, td { text-align: left; padding: 16px; border-bottom: 1px solid #eceef0; }
        th { background: #f3f4f6; font-weight: 600; color: #191c1d; }
        tr:last-child td { border-bottom: none; }
        .btn { padding: 8px 16px; border: none; border-radius: 4px; cursor: pointer; font-size: 14px; transition: all 0.2s; }
        .btn-primary { background: #00677f; color: #fff; }
        .btn-primary:hover { background: #005266; }
        .btn-danger { background: #ba1a1a; color: #fff; }
        .btn-danger:hover { background: #a01616; }
        .btn-cancel { background: #eceef0; border: 1px solid #bfc8cc; color: #40484c; }
        .btn-cancel:hover { background: #e1e3e4; }
        .btn-secondary { background: #8E24AA; color: #fff; }
        .btn-secondary:hover { background: #7B1FA2; }
        .loading, .empty { color: #40484c; padding: 40px; text-align: center; }
        .error { color: #ba1a1a; }
        .badge { display: inline-block; padding: 4px 12px; border-radius: 12px; font-size: 12px; font-weight: 500; }
        .badge-success { background: #d4edda; color: #155724; }
        .badge-warning { background: #fff3cd; color: #856404; }
        .actions { display: flex; gap: 8px; }
        .actions .btn { min-width: 100px; }
        .modal-overlay { display: none; position: fixed; top: 0; left: 0; right: 0; bottom: 0; background: rgba(0,0,0,0.5); align-items: center; justify-content: center; z-index: 1000; }
        .modal-overlay.show { display: flex; }
        .modal { background: #fbfcfe; border-radius: 8px; padding: 32px; width: 100%%; max-width: 400px; box-shadow: 0 4px 20px rgba(0,0,0,0.2); }
        .modal-wide { max-width: 90vw; max-height: 90vh; overflow: auto; }
        .heatmap { width: 100%%; border-collapse: collapse; font-size: 13px; }
        .heatmap th, .heatmap td { padding: 8px 12px; border: 1px solid #eceef0; text-align: center; }
        .heatmap th { background: #f3f4f6; font-weight: 600; }
        .heatmap .student-id { text-align: left; font-family: monospace; }
        .heatmap .cell-passed { background: #c8e6c9; color: #2e7d32; }
        .heatmap .cell-failed { background: #ffcdd2; color: #c62828; }
        .heatmap .cell-pending { background: #fff3e0; color: #ef6c00; }
        .heatmap .cell-none { background: #f5f5f5; color: #9e9e9e; }
        .heatmap .quiz-header { cursor: pointer; color: #00677f; }
        .heatmap .quiz-header:hover { background: #e3f2fd; }
        .progress-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px; }
        .progress-header h2 { margin: 0; }
        .progress-stats { display: flex; gap: 24px; margin-bottom: 16px; }
        .stat { text-align: center; }
        .stat-value { font-size: 24px; font-weight: 600; color: #00677f; }
        .stat-label { font-size: 12px; color: #40484c; }
        .modal h2 { margin: 0 0 8px 0; color: #191c1d; }
        .modal p { color: #40484c; margin-bottom: 24px; }
        .form-group { margin-bottom: 16px; }
        .form-group label { display: block; font-size: 14px; font-weight: 500; margin-bottom: 6px; color: #191c1d; }
        .form-group input { width: 100%%; padding: 10px; border: 1px solid #bfc8cc; border-radius: 4px; font-size: 14px; }
        .form-group input:focus { outline: none; border-color: #00677f; }
        .modal-actions { display: flex; gap: 12px; justify-content: flex-end; margin-top: 24px; }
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
    <div class="tabs">
        <button class="tab active" onclick="showTab('students')">Schüler</button>
        <button class="tab" onclick="showTab('distributions')">Verteilungen</button>
    </div>
    <div class="container">
        <div id="students-tab" class="card">
            <div class="card-body">
                <div id="students-list" class="loading">Laden...</div>
            </div>
        </div>

        <div id="distributions-tab" class="card" style="display:none;">
            <div class="card-body">
                <div id="distributions-list" class="loading">Laden...</div>
            </div>
        </div>
    </div>

    <div id="password-modal" class="modal-overlay">
        <div class="modal">
            <h2>Passwort setzen</h2>
            <p>Schüler: <strong id="pw-student-display"></strong></p>
            <form id="password-form">
                <input type="hidden" id="pw-student-id">
                <div class="form-group">
                    <label>Neues Passwort</label>
                    <input type="password" id="pw-password" required minlength="6" placeholder="Mindestens 6 Zeichen">
                </div>
                <div class="modal-actions">
                    <button type="button" class="btn btn-cancel" onclick="closeModal()">Abbrechen</button>
                    <button type="submit" class="btn btn-primary">Speichern</button>
                </div>
            </form>
        </div>
    </div>

    <div id="progress-modal" class="modal-overlay">
        <div class="modal modal-wide">
            <div class="progress-header">
                <h2 id="progress-title">Fortschritt</h2>
                <button class="btn btn-cancel" onclick="closeProgressModal()">Schließen</button>
            </div>
            <div class="progress-stats" id="progress-stats"></div>
            <div id="progress-content" class="loading">Laden...</div>
        </div>
    </div>

    <script>
        const API_BASE = '/portal/admin/api';

        async function loadStudents() {
            try {
                const resp = await fetch(API_BASE + '/students');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderStudents(Array.isArray(data) ? data : []);
            } catch (e) {
                document.getElementById('students-list').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        async function loadDistributions() {
            try {
                const resp = await fetch(API_BASE + '/distributions');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderDistributions(Array.isArray(data) ? data : []);
            } catch (e) {
                document.getElementById('distributions-list').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        function formatDate(ts) {
            if (!ts) return '-';
            return new Date(ts * 1000).toLocaleString('de-DE', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' });
        }

        function renderStudents(students) {
            if (students.length === 0) {
                document.getElementById('students-list').innerHTML = '<div class="empty">Keine Schüler vorhanden.</div>';
                return;
            }
            let html = '<table><thead><tr><th>Schüler-ID</th><th>Passwort</th><th>Erstellt</th><th>Aktionen</th></tr></thead><tbody>';
            students.forEach(s => {
                const badge = s.has_password ? '<span class="badge badge-success">Ja</span>' : '<span class="badge badge-warning">Nein</span>';
                html += '<tr><td style="font-family:monospace">' + s.id + '</td>';
                html += '<td>' + badge + '</td>';
                html += '<td>' + formatDate(s.created_at) + '</td>';
                html += '<td class="actions"><button class="btn btn-primary" onclick="showPasswordModal(\'' + s.id + '\')">' + (s.has_password ? 'Zurücksetzen' : 'Setzen') + '</button>';
                html += '<button class="btn btn-danger" onclick="deleteStudent(\'' + s.id + '\')">Löschen</button></td></tr>';
            });
            html += '</tbody></table>';
            document.getElementById('students-list').innerHTML = html;
        }

        function renderDistributions(distributions) {
            if (distributions.length === 0) {
                document.getElementById('distributions-list').innerHTML = '<div class="empty">Keine Verteilungen vorhanden.</div>';
                return;
            }
            let html = '<table><thead><tr><th>Titel</th><th>Lehrer</th><th>Shares</th><th>Erstellt</th><th>Aktionen</th></tr></thead><tbody>';
            distributions.forEach(d => {
                const title = d.title || '(Ohne Titel)';
                html += '<tr><td>' + title + '</td>';
                html += '<td>' + d.instructor_id + '</td>';
                html += '<td>' + (d.share_count || 0) + '</td>';
                html += '<td>' + formatDate(d.created_at) + '</td>';
                html += '<td class="actions"><a href="/portal/admin/progress/' + d.id + '" class="btn btn-secondary">Fortschritt</a>';
                if (d.screencast_room_code) {
                    const liveClass = d.screencast_active ? ' style="background:#4CAF50;"' : '';
                    html += '<a href="/portal/screencast/' + d.screencast_room_code + '/cast" class="btn btn-primary"' + liveClass + '>Screen</a>';
                }
                html += '</td></tr>';
            });
            html += '</tbody></table>';
            document.getElementById('distributions-list').innerHTML = html;
        }

        async function showProgress(distId, title) {
            currentDistId = distId;
            document.getElementById('progress-title').textContent = 'Fortschritt: ' + title;
            document.getElementById('progress-stats').innerHTML = '';
            document.getElementById('progress-content').innerHTML = '<div class="loading">Laden...</div>';
            document.getElementById('progress-modal').classList.add('show');

            try {
                // Erst Quizzes laden, dann direkt Detail anzeigen wenn nur 1 Quiz
                const resp = await fetch(API_BASE + '/progress?distribution_id=' + encodeURIComponent(distId));
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();

                // Wenn genau 1 Quiz, direkt Detailansicht zeigen
                if (data.quizzes && data.quizzes.length === 1) {
                    showQuizDetail(data.quizzes[0].id, data.quizzes[0].title);
                } else {
                    renderHeatmap(data);
                }
            } catch (e) {
                document.getElementById('progress-content').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        let currentDistId = null;

        function renderHeatmap(data) {
            if (!data.quizzes || data.quizzes.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="empty">Keine Quizzes in dieser Verteilung.</div>';
                return;
            }
            if (!data.students || data.students.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="empty">Keine Schüler in dieser Verteilung.</div>';
                return;
            }

            // Stats
            let totalCells = data.students.length * data.quizzes.length;
            let completed = 0, passed = 0;
            data.matrix.forEach(row => row.forEach(cell => {
                if (cell.status === 'completed' || cell.status === 'passed' || cell.status === 'failed') completed++;
                if (cell.status === 'passed') passed++;
            }));
            document.getElementById('progress-stats').innerHTML =
                '<div class="stat"><div class="stat-value">' + data.students.length + '</div><div class="stat-label">Schüler</div></div>' +
                '<div class="stat"><div class="stat-value">' + data.quizzes.length + '</div><div class="stat-label">Quizzes</div></div>' +
                '<div class="stat"><div class="stat-value">' + Math.round(completed/totalCells*100) + '%%</div><div class="stat-label">Bearbeitet</div></div>' +
                '<div class="stat"><div class="stat-value">' + Math.round(passed/totalCells*100) + '%%</div><div class="stat-label">Bestanden</div></div>';

            // Heatmap table - quiz titles are clickable
            let html = '<p style="margin-bottom:12px;color:#666;">Klicke auf ein Quiz für Details pro Frage.</p>';
            html += '<table class="heatmap"><thead><tr><th>Schüler</th>';
            data.quizzes.forEach(q => {
                html += '<th class="quiz-header" onclick="showQuizDetail(\'' + q.id + '\', \'' + q.title.replace(/'/g, "\\'") + '\')">' + q.title + '</th>';
            });
            html += '</tr></thead><tbody>';

            data.students.forEach((student, si) => {
                html += '<tr><td class="student-id">' + student.id + '</td>';
                data.quizzes.forEach((quiz, qi) => {
                    const cell = data.matrix[si][qi];
                    let cls = 'cell-none', txt = '-';
                    if (cell.status === 'passed') { cls = 'cell-passed'; txt = Math.round((cell.score||0)*100) + '%%'; }
                    else if (cell.status === 'failed') { cls = 'cell-failed'; txt = Math.round((cell.score||0)*100) + '%%'; }
                    else if (cell.status === 'in_progress') { cls = 'cell-pending'; txt = '...'; }
                    html += '<td class="' + cls + '">' + txt + '</td>';
                });
                html += '</tr>';
            });
            html += '</tbody></table>';
            document.getElementById('progress-content').innerHTML = html;
        }

        async function showQuizDetail(quizId, quizTitle) {
            document.getElementById('progress-title').textContent = 'Quiz: ' + quizTitle;
            document.getElementById('progress-stats').innerHTML = '';
            document.getElementById('progress-content').innerHTML = '<div class="loading">Laden...</div>';

            try {
                const resp = await fetch(API_BASE + '/quiz/' + encodeURIComponent(quizId) + '/detail');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderQuizDetail(data);
            } catch (e) {
                document.getElementById('progress-content').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        function renderQuizDetail(data) {
            if (!data.questions || data.questions.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="empty">Keine Fragen in diesem Quiz.</div>';
                return;
            }
            if (!data.students || data.students.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="empty">Noch keine Teilnehmer.</div>';
                return;
            }

            // Stats
            let totalStudents = data.students.length;
            let completed = data.students.filter(s => s.completed).length;
            let passed = data.students.filter(s => s.passed).length;
            document.getElementById('progress-stats').innerHTML =
                '<div class="stat"><div class="stat-value">' + totalStudents + '</div><div class="stat-label">Teilnehmer</div></div>' +
                '<div class="stat"><div class="stat-value">' + data.questions.length + '</div><div class="stat-label">Fragen</div></div>' +
                '<div class="stat"><div class="stat-value">' + completed + '</div><div class="stat-label">Abgeschlossen</div></div>' +
                '<div class="stat"><div class="stat-value">' + passed + '</div><div class="stat-label">Bestanden</div></div>';

            // Back button + Detail table
            let html = '<button class="btn btn-cancel" onclick="backToOverview()" style="margin-bottom:12px;">← Zurück zur Übersicht</button>';
            html += '<table class="heatmap"><thead><tr><th>Schüler</th>';
            data.questions.forEach((q, i) => {
                html += '<th title="' + q.text.replace(/"/g, '&quot;') + '">F' + (i+1) + '</th>';
            });
            html += '<th>Gesamt</th></tr></thead><tbody>';

            data.students.forEach(student => {
                html += '<tr><td class="student-id">' + student.student_id + '</td>';
                data.questions.forEach(q => {
                    const correct = student.answers && student.answers[q.id];
                    if (correct === true) {
                        html += '<td class="cell-passed">✓</td>';
                    } else if (correct === false) {
                        html += '<td class="cell-failed">✗</td>';
                    } else {
                        html += '<td class="cell-none">-</td>';
                    }
                });
                // Total score
                if (student.total_score !== null && student.total_score !== undefined) {
                    const cls = student.passed ? 'cell-passed' : 'cell-failed';
                    html += '<td class="' + cls + '">' + Math.round(student.total_score * 100) + '%%</td>';
                } else {
                    html += '<td class="cell-none">-</td>';
                }
                html += '</tr>';
            });
            html += '</tbody></table>';
            document.getElementById('progress-content').innerHTML = html;
        }

        function backToOverview() {
            if (currentDistId) {
                showProgress(currentDistId, document.getElementById('progress-title').textContent.replace('Quiz: ', ''));
            } else {
                closeProgressModal();
            }
        }

        function closeProgressModal() {
            document.getElementById('progress-modal').classList.remove('show');
            currentDistId = null;
        }

        async function deleteStudent(id) {
            if (!confirm('Schüler "' + id + '" wirklich löschen? Alle zugehörigen Shares werden ebenfalls gelöscht.')) return;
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
            document.getElementById('pw-student-display').textContent = id;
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
                loadStudents();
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
			// Use OIDC Issuer URL for Graph API (OpenCloud server), not classes service PublicURL
			isAdmin, err := auth.CheckGroupMembership(r.Context(), session.OIDCToken, s.config.OIDC.Issuer, s.config.API.AdminGroup)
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
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {s.config.OIDC.RedirectURL},
	}

	req, err := http.NewRequestWithContext(ctx, "POST", tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// OpenCloud requires client_secret_basic (HTTP Basic Auth)
	req.SetBasicAuth(s.config.OIDC.ClientID, s.config.OIDC.ClientSecret)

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
	// Use OIDC Issuer URL for Graph API (OpenCloud server), not classes service PublicURL
	url := s.config.OIDC.Issuer + "/graph/v1.0/me?$expand=memberOf"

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
        <p><a href="/portal/admin/login">Erneut anmelden</a> | <a href="/portal">Zurück zum Portal</a></p>
    </div>
</body>
</html>`, title, title, message)

	w.Write([]byte(html))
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

// AdminProgressPage renders a standalone progress page for a distribution.
// GET /portal/admin/progress/{distributionId}
func (s *classesService) AdminProgressPage(w http.ResponseWriter, r *http.Request) {
	// Session is already validated by adminSessionMiddleware
	session := s.getAdminSession(r)
	if session == nil {
		http.Redirect(w, r, "/portal/admin/login", http.StatusFound)
		return
	}

	// Get distribution ID from URL parameter
	distributionID := chi.URLParam(r, "distributionId")

	if distributionID == "" {
		http.Error(w, "Distribution ID required", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")

	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Fortschritt - Classes Admin</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #fbfcfe; color: #191c1d; line-height: 1.5; }
        .header { background: #00677f; color: white; padding: 16px 24px; display: flex; justify-content: space-between; align-items: center; }
        .header h1 { font-size: 1.25rem; font-weight: 500; }
        .header a { color: white; text-decoration: none; opacity: 0.9; }
        .header a:hover { opacity: 1; }
        .container { max-width: 95vw; margin: 24px auto; padding: 0 24px; }
        .card { background: white; border-radius: 8px; box-shadow: 0 1px 3px rgba(0,0,0,0.1); padding: 24px; margin-bottom: 24px; }
        .loading { text-align: center; padding: 40px; color: #666; }
        .error { color: #ba1a1a; padding: 20px; text-align: center; }
        .progress-stats { display: flex; gap: 24px; margin-bottom: 24px; flex-wrap: wrap; }
        .stat { text-align: center; padding: 16px 24px; background: #f3f4f6; border-radius: 8px; }
        .stat-value { font-size: 28px; font-weight: 600; color: #00677f; }
        .stat-label { font-size: 13px; color: #40484c; margin-top: 4px; }
        .heatmap { width: 100%%; border-collapse: collapse; font-size: 13px; }
        .heatmap th, .heatmap td { padding: 10px 14px; border: 1px solid #eceef0; text-align: center; }
        .heatmap th { background: #f3f4f6; font-weight: 600; position: sticky; top: 0; }
        .heatmap .student-id { text-align: left; font-family: monospace; font-weight: 500; }
        .heatmap .cell-passed { background: #c8e6c9; color: #2e7d32; }
        .heatmap .cell-failed { background: #ffcdd2; color: #c62828; }
        .heatmap .cell-pending { background: #fff3e0; color: #ef6c00; }
        .heatmap .cell-none { background: #f5f5f5; color: #9e9e9e; }
        .back-link { display: inline-block; margin-bottom: 16px; color: #00677f; text-decoration: none; }
        .back-link:hover { text-decoration: underline; }
        .user-info { font-size: 0.9rem; }
    </style>
</head>
<body>
    <div class="header">
        <h1>Fortschritt</h1>
        <div class="user-info">
            %s
            <a href="/portal/admin/logout" style="margin-left: 16px;">Abmelden</a>
        </div>
    </div>
    <div class="container">
        <a href="/portal/admin/" class="back-link">← Zurück zur Übersicht</a>
        <div class="card">
            <div id="progress-stats" class="progress-stats"></div>
            <div id="progress-content" class="loading">Laden...</div>
        </div>
    </div>
    <script>
        const DISTRIBUTION_ID = '%s';
        const API_BASE = '/portal/admin/api';

        async function loadProgress() {
            try {
                // Load progress data
                const resp = await fetch(API_BASE + '/progress?distribution_id=' + encodeURIComponent(DISTRIBUTION_ID));
                if (!resp.ok) throw new Error('Fehler beim Laden: ' + resp.status);
                const data = await resp.json();

                // If exactly 1 quiz, load detail directly
                if (data.quizzes && data.quizzes.length === 1) {
                    loadQuizDetail(data.quizzes[0].id, data.quizzes[0].title);
                } else if (data.quizzes && data.quizzes.length > 1) {
                    renderOverview(data);
                } else {
                    document.getElementById('progress-content').innerHTML = '<div class="error">Keine Quizzes in dieser Verteilung.</div>';
                }
            } catch (e) {
                document.getElementById('progress-content').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        function renderOverview(data) {
            if (!data.students || data.students.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="error">Keine Schüler in dieser Verteilung.</div>';
                return;
            }

            // Stats
            let totalCells = data.students.length * data.quizzes.length;
            let completed = 0, passed = 0;
            data.matrix.forEach(row => row.forEach(cell => {
                if (cell.status === 'completed' || cell.status === 'passed' || cell.status === 'failed') completed++;
                if (cell.status === 'passed') passed++;
            }));
            document.getElementById('progress-stats').innerHTML =
                '<div class="stat"><div class="stat-value">' + data.students.length + '</div><div class="stat-label">Schüler</div></div>' +
                '<div class="stat"><div class="stat-value">' + data.quizzes.length + '</div><div class="stat-label">Quizzes</div></div>' +
                '<div class="stat"><div class="stat-value">' + Math.round(completed/totalCells*100) + '%%</div><div class="stat-label">Bearbeitet</div></div>' +
                '<div class="stat"><div class="stat-value">' + Math.round(passed/totalCells*100) + '%%</div><div class="stat-label">Bestanden</div></div>';

            // Overview table
            let html = '<p style="margin-bottom:16px;color:#666;">Klicke auf ein Quiz für die Detailansicht.</p>';
            html += '<table class="heatmap"><thead><tr><th>Schüler</th>';
            data.quizzes.forEach(q => {
                html += '<th style="cursor:pointer;color:#00677f;" onclick="loadQuizDetail(\'' + q.id + '\', \'' + q.title.replace(/'/g, "\\'") + '\')">' + q.title + '</th>';
            });
            html += '</tr></thead><tbody>';

            data.students.forEach((student, si) => {
                html += '<tr><td class="student-id">' + student.id + '</td>';
                data.quizzes.forEach((quiz, qi) => {
                    const cell = data.matrix[si][qi];
                    let cls = 'cell-none', txt = '-';
                    if (cell.status === 'passed') { cls = 'cell-passed'; txt = Math.round((cell.score||0)*100) + '%%'; }
                    else if (cell.status === 'failed') { cls = 'cell-failed'; txt = Math.round((cell.score||0)*100) + '%%'; }
                    else if (cell.status === 'in_progress') { cls = 'cell-pending'; txt = '...'; }
                    html += '<td class="' + cls + '">' + txt + '</td>';
                });
                html += '</tr>';
            });
            html += '</tbody></table>';
            document.getElementById('progress-content').innerHTML = html;
        }

        async function loadQuizDetail(quizId, quizTitle) {
            document.getElementById('progress-stats').innerHTML = '';
            document.getElementById('progress-content').innerHTML = '<div class="loading">Laden...</div>';

            try {
                const resp = await fetch(API_BASE + '/quiz/' + encodeURIComponent(quizId) + '/detail');
                if (!resp.ok) throw new Error('Fehler beim Laden');
                const data = await resp.json();
                renderQuizDetail(data, quizTitle);
            } catch (e) {
                document.getElementById('progress-content').innerHTML = '<div class="error">' + e.message + '</div>';
            }
        }

        function renderQuizDetail(data, quizTitle) {
            if (!data.questions || data.questions.length === 0) {
                document.getElementById('progress-content').innerHTML = '<div class="error">Keine Fragen in diesem Quiz.</div>';
                return;
            }

            // Stats
            let totalStudents = data.students ? data.students.length : 0;
            let completed = data.students ? data.students.filter(s => s.completed).length : 0;
            let passed = data.students ? data.students.filter(s => s.passed).length : 0;
            document.getElementById('progress-stats').innerHTML =
                '<div class="stat"><div class="stat-value">' + totalStudents + '</div><div class="stat-label">Schüler</div></div>' +
                '<div class="stat"><div class="stat-value">' + data.questions.length + '</div><div class="stat-label">Fragen</div></div>' +
                '<div class="stat"><div class="stat-value">' + completed + '</div><div class="stat-label">Abgeschlossen</div></div>' +
                '<div class="stat"><div class="stat-value">' + passed + '</div><div class="stat-label">Bestanden</div></div>';

            // Detail table with questions as columns
            let html = '<h3 style="margin-bottom:16px;">' + quizTitle + '</h3>';
            html += '<table class="heatmap"><thead><tr><th>Schüler</th>';
            data.questions.forEach((q, i) => {
                html += '<th title="' + (q.text || '').replace(/"/g, '&quot;') + '">F' + (i+1) + '</th>';
            });
            html += '<th>Gesamt</th></tr></thead><tbody>';

            if (data.students && data.students.length > 0) {
                data.students.forEach(student => {
                    html += '<tr><td class="student-id">' + student.student_id + '</td>';
                    data.questions.forEach(q => {
                        const correct = student.answers && student.answers[q.id];
                        if (correct === true) {
                            html += '<td class="cell-passed">✓</td>';
                        } else if (correct === false) {
                            html += '<td class="cell-failed">✗</td>';
                        } else {
                            html += '<td class="cell-none">-</td>';
                        }
                    });
                    // Total score
                    if (student.total_score !== null && student.total_score !== undefined) {
                        const cls = student.passed ? 'cell-passed' : 'cell-failed';
                        html += '<td class="' + cls + '">' + Math.round(student.total_score * 100) + '%%</td>';
                    } else {
                        html += '<td class="cell-none">-</td>';
                    }
                    html += '</tr>';
                });
            } else {
                html += '<tr><td colspan="' + (data.questions.length + 2) + '" class="cell-none">Noch keine Teilnehmer</td></tr>';
            }
            html += '</tbody></table>';
            document.getElementById('progress-content').innerHTML = html;
        }

        // Load on page load
        loadProgress();
    </script>
</body>
</html>`, session.DisplayName, distributionID)

	w.Write([]byte(html))
}

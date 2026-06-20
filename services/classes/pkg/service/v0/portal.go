package svc

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/render"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nuTechnologies/opencloud_classes/pkg/auth"
	"github.com/nuTechnologies/opencloud_classes/pkg/service/v0/db"
	"golang.org/x/crypto/bcrypt"
)

// contextKey is a custom type for context keys.
type contextKey string

const (
	ctxKeyStudentID contextKey = "studentID"
)

// PortalClaims defines the JWT claims for portal authentication.
type PortalClaims struct {
	StudentID string `json:"student_id"`
	jwt.RegisteredClaims
}

// LoginRequest is the request body for login.
type LoginRequest struct {
	StudentID string `json:"student_id"`
	Password  string `json:"password"`
}

// SetPasswordRequest is the request body for admin password setting.
type SetPasswordRequest struct {
	StudentID string `json:"student_id"`
	Password  string `json:"password"`
}

// LoginResponse is the response for login.
type LoginResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

// PortalLogin handles student login.
func (s *classesService) PortalLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	if req.StudentID == "" || req.Password == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "student_id and password are required"})
		return
	}

	// Validate credentials
	student, err := s.store.ValidateStudent(ctx, req.StudentID, req.Password)
	if err != nil {
		s.logger.Debug().Err(err).Str("student", req.StudentID).Msg("login failed")
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "invalid credentials"})
		return
	}

	// Generate JWT
	expiresAt := time.Now().Add(time.Duration(s.config.Portal.SessionTTL) * time.Minute)
	claims := PortalClaims{
		StudentID: student.ID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "classes",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(s.config.Portal.JWTSecret))
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to sign token")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "internal error"})
		return
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, LoginResponse{
		Token:     tokenString,
		ExpiresAt: expiresAt.Unix(),
	})
}

// PortalLogout handles student logout.
func (s *classesService) PortalLogout(w http.ResponseWriter, r *http.Request) {
	// JWT-based auth doesn't require server-side logout
	// Client should simply discard the token
	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "logged out"})
}

// GetAssignments returns the student's assignments with quiz information.
func (s *classesService) GetAssignments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	studentID, ok := ctx.Value(ctxKeyStudentID).(string)
	if !ok || studentID == "" {
		render.Status(r, http.StatusUnauthorized)
		render.JSON(w, r, map[string]string{"error": "unauthorized"})
		return
	}

	assignments, err := s.store.GetStudentAssignments(ctx, studentID)
	if err != nil {
		s.logger.Error().Err(err).Str("student", studentID).Msg("failed to get assignments")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to get assignments"})
		return
	}

	// Enrich assignments with quiz, screencast, and thema information
	for _, assignment := range assignments {
		// Get the share to find the distribution ID
		share, err := s.store.GetShare(ctx, assignment.ID)
		if err != nil || share == nil {
			continue
		}

		// For learn-type assignments, generate thema launch token
		if assignment.Type == "learn" {
			themaToken, err := s.generateThemaLaunchToken(studentID, share.ClassDistributionID)
			if err != nil {
				s.logger.Warn().Err(err).Msg("failed to generate thema launch token")
			} else {
				assignment.ShareLink = fmt.Sprintf("%s/portal/thema/%s?token=%s", s.config.PublicURL, share.ClassDistributionID, themaToken)
			}
		}

		// Get quizzes for this distribution
		quizzes, err := s.store.GetQuizzesByDistribution(ctx, share.ClassDistributionID)
		if err != nil {
			s.logger.Warn().Err(err).Str("distributionId", share.ClassDistributionID).Msg("failed to get quizzes for distribution")
		} else {
			for _, quiz := range quizzes {
				// Generate launch token for this student+quiz combination
				launchToken, err := s.generateQuizLaunchToken(studentID, quiz.ID, share.ID)
				if err != nil {
					s.logger.Warn().Err(err).Msg("failed to generate quiz launch token")
					launchToken = ""
				}
				assignment.Quizzes = append(assignment.Quizzes, db.QuizInfo{
					ID:          quiz.ID,
					Title:       quiz.Title,
					Type:        quiz.Type,
					LaunchToken: launchToken,
				})
			}
		}

		// Get screencast room for this distribution
		screencastRoom, err := s.store.GetScreencastRoomByDistribution(ctx, share.ClassDistributionID)
		if err != nil {
			s.logger.Debug().Err(err).Str("distributionId", share.ClassDistributionID).Msg("no screencast room for distribution")
		} else if screencastRoom != nil {
			assignment.ScreencastRoomCode = screencastRoom.RoomCode
			assignment.ScreencastActive = screencastRoom.IsActive
		}
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, assignments)
}

// portalAuthMiddleware validates JWT tokens for portal routes.
func (s *classesService) portalAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "missing authorization header"})
			return
		}

		// Extract token from "Bearer <token>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "invalid authorization header"})
			return
		}

		tokenString := parts[1]

		// Parse and validate token
		claims := &PortalClaims{}
		token, err := jwt.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(s.config.Portal.JWTSecret), nil
		})

		if err != nil || !token.Valid {
			s.logger.Debug().Err(err).Msg("invalid token")
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "invalid token"})
			return
		}

		// Add student ID to context
		ctx := context.WithValue(r.Context(), ctxKeyStudentID, claims.StudentID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// adminAuthMiddleware validates admin access via OIDC group membership with token fallback.
// Priority: 1) OIDC group membership (if CLASSES_ADMIN_GROUP configured)
//
//	2) Admin token (if CLASSES_ADMIN_TOKEN configured)
func (s *classesService) adminAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// Check if any auth method is configured
		hasAdminGroup := s.config.API.AdminGroup != ""
		hasAdminToken := s.config.Admin.Token != ""

		if !hasAdminGroup && !hasAdminToken {
			s.logger.Warn().Msg("admin auth: no authentication method configured")
			render.Status(r, http.StatusForbidden)
			render.JSON(w, r, map[string]string{"error": "admin access not configured"})
			return
		}

		// Extract Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "missing authorization header"})
			return
		}

		// Extract bearer token
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			render.Status(r, http.StatusUnauthorized)
			render.JSON(w, r, map[string]string{"error": "invalid authorization header"})
			return
		}
		token := parts[1]

		// Strategy 1: Try OIDC group membership (if configured)
		if hasAdminGroup {
			isAdmin, err := auth.CheckGroupMembership(ctx, token, s.config.PublicURL, s.config.API.AdminGroup)
			if err != nil {
				s.logger.Debug().Err(err).
					Str("group", s.config.API.AdminGroup).
					Msg("admin auth: group membership check failed")
				// Fall through to token auth
			} else if isAdmin {
				s.logger.Info().
					Str("group", s.config.API.AdminGroup).
					Msg("admin auth: access granted via OIDC group membership")
				next.ServeHTTP(w, r)
				return
			} else {
				s.logger.Debug().
					Str("group", s.config.API.AdminGroup).
					Msg("admin auth: user not in admin group")
				// Fall through to token auth
			}
		}

		// Strategy 2: Fallback to admin token (if configured)
		if hasAdminToken && token == s.config.Admin.Token {
			s.logger.Info().Msg("admin auth: access granted via admin token")
			next.ServeHTTP(w, r)
			return
		}

		// All authentication methods failed
		s.logger.Warn().
			Bool("admin_group_configured", hasAdminGroup).
			Bool("admin_token_configured", hasAdminToken).
			Msg("admin auth: access denied")
		render.Status(r, http.StatusForbidden)
		render.JSON(w, r, map[string]string{"error": "admin access denied"})
	})
}

// AdminSetPassword sets or resets a student's password.
func (s *classesService) AdminSetPassword(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req SetPasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "invalid request body"})
		return
	}

	if req.StudentID == "" || req.Password == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "student_id and password are required"})
		return
	}

	// Check if student exists
	student, err := s.store.GetStudent(ctx, req.StudentID)
	if err != nil {
		s.logger.Error().Err(err).Str("student", req.StudentID).Msg("failed to get student")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "internal error"})
		return
	}

	if student == nil {
		render.Status(r, http.StatusNotFound)
		render.JSON(w, r, map[string]string{"error": "student not found"})
		return
	}

	// Hash the password
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to hash password")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "internal error"})
		return
	}

	// Update password
	if err := s.store.UpdateStudentPassword(ctx, req.StudentID, string(passwordHash)); err != nil {
		s.logger.Error().Err(err).Str("student", req.StudentID).Msg("failed to update password")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to update password"})
		return
	}

	s.logger.Info().Str("student", req.StudentID).Msg("password updated by admin")

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "password updated"})
}

// AdminStudentInfo is the response for listing students (without password hash).
type AdminStudentInfo struct {
	ID          string `json:"id"`
	HasPassword bool   `json:"has_password"`
	CreatedAt   int64  `json:"created_at"`
}

// AdminDistributionInfo is the response for listing distributions with share count.
type AdminDistributionInfo struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Type               string `json:"type"`
	InstructorID       string `json:"instructor_id"`
	ShareCount         int    `json:"share_count"`
	CreatedAt          int64  `json:"created_at"`
	ScreencastRoomCode string `json:"screencast_room_code,omitempty"`
	ScreencastActive   bool   `json:"screencast_active,omitempty"`
}

// AdminListStudents returns all students (for admin UI).
func (s *classesService) AdminListStudents(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	students, err := s.store.ListAllStudents(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to list students")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to list students"})
		return
	}

	// Convert to response format (hide password hash)
	var result []AdminStudentInfo
	for _, student := range students {
		result = append(result, AdminStudentInfo{
			ID:          student.ID,
			HasPassword: student.PasswordHash != "",
			CreatedAt:   student.CreatedAt.Unix(),
		})
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, result)
}

// AdminDeleteStudent deletes a student and all their shares.
func (s *classesService) AdminDeleteStudent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	studentID := chi.URLParam(r, "studentId")
	if studentID == "" {
		render.Status(r, http.StatusBadRequest)
		render.JSON(w, r, map[string]string{"error": "student_id is required"})
		return
	}

	if err := s.store.DeleteStudent(ctx, studentID); err != nil {
		s.logger.Error().Err(err).Str("student", studentID).Msg("failed to delete student")
		if err.Error() == "student not found" {
			render.Status(r, http.StatusNotFound)
			render.JSON(w, r, map[string]string{"error": "student not found"})
			return
		}
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to delete student"})
		return
	}

	s.logger.Info().Str("student", studentID).Msg("student deleted by admin")

	render.Status(r, http.StatusOK)
	render.JSON(w, r, map[string]string{"status": "deleted"})
}

// AdminListDistributions returns all distributions with share counts.
func (s *classesService) AdminListDistributions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	distributions, err := s.store.ListAllDistributions(ctx)
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to list distributions")
		render.Status(r, http.StatusInternalServerError)
		render.JSON(w, r, map[string]string{"error": "failed to list distributions"})
		return
	}

	// Get share counts and screencast info for each distribution
	var result []AdminDistributionInfo
	for _, dist := range distributions {
		shares, _ := s.store.GetDistributionShares(ctx, dist.ID)
		info := AdminDistributionInfo{
			ID:           dist.ID,
			Title:        dist.Title,
			Type:         dist.Type,
			InstructorID: dist.InstructorID,
			ShareCount:   len(shares),
			CreatedAt:    dist.CreatedAt.Unix(),
		}

		// Check for screencast room
		screencastRoom, err := s.store.GetScreencastRoomByDistribution(ctx, dist.ID)
		if err == nil && screencastRoom != nil {
			info.ScreencastRoomCode = screencastRoom.RoomCode
			info.ScreencastActive = screencastRoom.IsActive
		}

		result = append(result, info)
	}

	render.Status(r, http.StatusOK)
	render.JSON(w, r, result)
}

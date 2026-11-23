package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/Embeded-playground/Goparkir/internal/domain"
	"github.com/Embeded-playground/Goparkir/internal/middleware"
	"github.com/Embeded-playground/Goparkir/internal/service"
	"github.com/go-chi/chi/v5"
)

// AuthHandler handles authentication and user management HTTP routes.
type AuthHandler struct {
	authService *service.AuthService
}

// NewAuthHandler creates a new AuthHandler instance.
func NewAuthHandler(authService *service.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

// RegisterRoutes registers clean unversioned authentication and admin endpoints onto the router.
func (h *AuthHandler) RegisterRoutes(r chi.Router) {
	// Public auth route
	r.Post("/auth/login", h.Login)

	// Protected user routes
	r.Group(func(pr chi.Router) {
		pr.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		pr.Get("/auth/me", h.GetMe)
		pr.Put("/auth/me", h.UpdateMe)
	})

	// Protected admin routes (Super Administrator only)
	r.Group(func(ar chi.Router) {
		ar.Use(middleware.JWTAuth(h.authService, WriteSimpleError))
		ar.Use(middleware.RequireRole(WriteSimpleError, domain.RoleSuperAdmin))
		ar.Get("/admin/users", h.ListUsers)
		ar.Post("/admin/users", h.CreateUser)
		ar.Delete("/admin/users/{id}", h.DeleteUser)
	})
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid request payload", "INVALID_REQUEST_BODY", err.Error(), nil)
		return
	}

	var valErrors []ValidationError
	if strings.TrimSpace(req.Email) == "" {
		valErrors = append(valErrors, ValidationError{Field: "email", Rule: "required", Message: "Email is required"})
	}
	if strings.TrimSpace(req.Password) == "" {
		valErrors = append(valErrors, ValidationError{Field: "password", Rule: "required", Message: "Password is required"})
	}
	if len(valErrors) > 0 {
		WriteError(w, r, http.StatusUnprocessableEntity, "Validation failed", "VALIDATION_FAILED", "Mandatory fields missing", valErrors)
		return
	}

	loginData, err := h.authService.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredentials) {
			WriteError(w, r, http.StatusUnauthorized, "Invalid email or password", "AUTH_INVALID_CREDENTIALS", "Password mismatch for provided email address", nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Authentication failed", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Authentication successful", loginData, nil)
}

func (h *AuthHandler) GetMe(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetUserClaims(r.Context())
	if claims == nil {
		WriteError(w, r, http.StatusUnauthorized, "Unauthorized", "AUTH_UNAUTHORIZED", "Missing user claims", nil)
		return
	}

	user, err := h.authService.GetProfile(r.Context(), claims.UserID)
	if err != nil {
		WriteError(w, r, http.StatusNotFound, "User not found", "USER_NOT_FOUND", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "User profile successfully retrieved", user, nil)
}

type updateMeRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	claims := middleware.GetUserClaims(r.Context())
	if claims == nil {
		WriteError(w, r, http.StatusUnauthorized, "Unauthorized", "AUTH_UNAUTHORIZED", "Missing user claims", nil)
		return
	}

	var req updateMeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid request payload", "INVALID_REQUEST_BODY", err.Error(), nil)
		return
	}

	user, err := h.authService.UpdateProfile(r.Context(), claims.UserID, req.Name, req.Email)
	if err != nil {
		if errors.Is(err, service.ErrEmailExists) {
			WriteError(w, r, http.StatusConflict, "Email already in use", "EMAIL_ALREADY_EXISTS", err.Error(), nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Failed to update profile", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusOK, "Profile updated successfully", user, nil)
}

func (h *AuthHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.authService.ListUsers(r.Context())
	if err != nil {
		WriteError(w, r, http.StatusInternalServerError, "Failed to list users", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	pagination := &Pagination{
		CurrentPage: 1,
		PerPage:     len(users),
		TotalItems:  len(users),
		TotalPages:  1,
	}

	WriteSuccess(w, r, http.StatusOK, "Administrator account list loaded", &users, pagination)
}

type createUserRequest struct {
	Name     string      `json:"name"`
	Email    string      `json:"email"`
	Password string      `json:"password"`
	Role     domain.Role `json:"role"`
}

func (h *AuthHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, http.StatusBadRequest, "Invalid request payload", "INVALID_REQUEST_BODY", err.Error(), nil)
		return
	}

	var valErrors []ValidationError
	if strings.TrimSpace(req.Name) == "" {
		valErrors = append(valErrors, ValidationError{Field: "name", Rule: "required", Message: "Name is required"})
	}
	if strings.TrimSpace(req.Email) == "" {
		valErrors = append(valErrors, ValidationError{Field: "email", Rule: "required", Message: "Email is required"})
	}
	if strings.TrimSpace(req.Password) == "" {
		valErrors = append(valErrors, ValidationError{Field: "password", Rule: "required", Message: "Password is required"})
	}
	if strings.TrimSpace(string(req.Role)) == "" {
		valErrors = append(valErrors, ValidationError{Field: "role", Rule: "required", Message: "Role is required"})
	}
	if len(valErrors) > 0 {
		WriteError(w, r, http.StatusUnprocessableEntity, "Validation failed", "VALIDATION_FAILED", "Mandatory fields missing", valErrors)
		return
	}

	user, err := h.authService.CreateUser(r.Context(), req.Name, req.Email, req.Password, req.Role)
	if err != nil {
		if errors.Is(err, service.ErrEmailExists) {
			WriteError(w, r, http.StatusConflict, "Creation failed: Email already registered", "USER_EMAIL_ALREADY_EXISTS", err.Error(), nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Failed to create user", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	WriteSuccess(w, r, http.StatusCreated, "New administrator account created", user, nil)
}

func (h *AuthHandler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		WriteError(w, r, http.StatusBadRequest, "User ID required", "INVALID_REQUEST", "Missing user id parameter", nil)
		return
	}

	if err := h.authService.DeleteUser(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrUserNotFound) {
			WriteError(w, r, http.StatusNotFound, "User not found", "USER_NOT_FOUND", err.Error(), nil)
			return
		}
		WriteError(w, r, http.StatusInternalServerError, "Failed to delete user", "INTERNAL_SERVER_ERROR", err.Error(), nil)
		return
	}

	type deleteResponse struct {
		DeletedUserID string `json:"deleted_user_id"`
	}
	resp := &deleteResponse{DeletedUserID: id}
	WriteSuccess(w, r, http.StatusOK, "Administrator account removed", resp, nil)
}

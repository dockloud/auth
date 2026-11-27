package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"github.com/dockloud/auth/internal/domain/user"
	"github.com/golang-jwt/jwt/v5"
)

type Repository interface {
	Create(ctx context.Context, username string, passwordHash string, email string) (*user.User, error)
	Get(ctx context.Context, uid string) (*user.User, error)
	Update(ctx context.Context, uid string, username *string, email *string, passwordHash *string) (*user.User, error)
	Delete(ctx context.Context, uid string) (*user.User, error)
	Search(ctx context.Context, uid *string, username *string, email *string) (*user.SearchResult, error)
	Authenticate(ctx context.Context, email string, passwordHash string) (*user.User, error)
}

type Service struct {
	repository Repository
	secret     []byte
	issuer     string
}

var (
	ErrUsernameTaken = errors.New("username already taken")
	ErrEmailTaken    = errors.New("email already taken")
	ErrUserNotFound  = errors.New("auth not found")
)

func NewService(repository Repository, secret []byte, issuer string) *Service {
	return &Service{
		repository: repository,
		secret:     secret,
		issuer:     issuer,
	}
}

func hashPassword(password string, secret []byte) string {
	passwordBytes := []byte(password)

	h := hmac.New(sha256.New, secret)
	h.Write(passwordBytes)
	signatureBytes := h.Sum(nil)
	signatureHex := hex.EncodeToString(signatureBytes)

	return signatureHex
}

func generateJWTToken(uid, issuer string, secret []byte) (*LoginOutput, error) {
	created := time.Now()
	expires := created.Add(time.Hour * 2)

	claims := jwt.MapClaims{
		"sub": uid,            // идентификатор
		"iss": issuer,         // кем выдан
		"iat": created.Unix(), // когда выдан
		"exp": expires.Unix(), // когда истекает
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(secret)
	if err != nil {
		return nil, err
	}

	return &LoginOutput{
		UID:       uid,
		JWTToken:  tokenString,
		ExpiresAt: expires,
	}, nil
}

func (s *Service) Register(ctx context.Context, input *RegisterInput) (*RegisterOutput, error) {
	if err := user.ValidateUsername(input.Username); err != nil {
		return nil, err
	}
	if err := user.ValidateEmail(input.Email); err != nil {
		return nil, err
	}
	if err := user.ValidatePassword(input.Password); err != nil {
		return nil, err
	}

	searchResult, err := s.repository.Search(ctx, nil, &input.Username, &input.Email)
	if err != nil {
		return nil, err
	}

	switch {
	case searchResult.UsernameExists:
		return nil, ErrUsernameTaken
	case searchResult.EmailExists:
		return nil, ErrEmailTaken
	}

	password := hashPassword(input.Password, s.secret)
	u, err := s.repository.Create(ctx, input.Username, password, input.Email)
	if err != nil {
		return nil, err
	}

	return &RegisterOutput{
		UID:      u.UID,
		Username: u.Username,
		Email:    u.Email,
	}, nil
}

func (s *Service) Login(ctx context.Context, input *LoginInput) (*LoginOutput, error) {
	if err := user.ValidateEmail(input.Email); err != nil {
		return nil, err
	}

	password := hashPassword(input.Password, s.secret)
	u, err := s.repository.Authenticate(ctx, input.Email, password)
	if err != nil {
		return nil, err
	}

	output, err := generateJWTToken(u.UID, s.issuer, s.secret)
	if err != nil {
		return nil, err
	}

	return output, nil
}

func (s *Service) Update(ctx context.Context, uid string, input *UpdateInput) error {
	if input.Username != nil {
		if err := user.ValidateUsername(*input.Username); err != nil {
			return err
		}
	}
	if input.Email != nil {
		if err := user.ValidateEmail(*input.Email); err != nil {
			return err
		}
	}
	if input.Password != nil {
		if err := user.ValidatePassword(*input.Password); err != nil {
			return err
		}
	}

	_, err := s.repository.Update(ctx, uid, input.Username, input.Email, input.Password)
	if err != nil {
		return err
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, uid string) error {
	searchResult, err := s.repository.Search(ctx, &uid, nil, nil)
	if err != nil {
		return err
	}

	if !searchResult.UIDExists {
		return ErrUserNotFound
	}

	_, err = s.repository.Delete(ctx, uid)
	if err != nil {
		return err
	}

	return nil
}

package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/apexfintech/crm/services/iam/internal/domain"
)

const (
	// refreshTokenBytes la do dai ngau nhien cua secret refresh token.
	//
	// 32 byte = 256 bit, du manh de khong do duoc. Secret duoc ma hoa Base64
	// URL-safe de moi duoc gui trong cookie HttpOnly.
	refreshTokenBytes = 32
	// defaultRefreshTokenTTL la thoi gian song cua refresh token.
	//
	// Access token song 15 phut. Refresh token song 7 ngay: du dai de nguoi
	// dung khong phai dang nhap lai moi ngay, ngan du cho phep tin gia.
	defaultRefreshTokenTTL = 7 * 24 * time.Hour
)

// ErrRefreshTokenInvalid bao refresh token khong hop le: khong ton tai, het
// han, da dung hoac bi thu hoi.
//
// Moi nguyen nhan dung chung ma loi, khong lo ra ngoai chi tiet nao ve trang
// thai token.
var ErrRefreshTokenInvalid = errors.New("refresh token khong hop le")

// RefreshTokenIssuer tao refresh token.
//
// Refresh token KHONG phai JWT. No la chuoi ngau nhien dai, luu hash SHA-256
// o server. Ly do: JWT khong the thu hoi duoc ngay, con refresh token thi
// server kiem tra bang bang ghi trong database.
type RefreshTokenIssuer struct {
	ttl time.Duration
}

// NewRefreshTokenIssuer tao bo phat refresh token. ttl khong duong thi dung
// gia tri mac dinh.
func NewRefreshTokenIssuer(ttl time.Duration) *RefreshTokenIssuer {
	if ttl <= 0 {
		ttl = defaultRefreshTokenTTL
	}
	return &RefreshTokenIssuer{ttl: ttl}
}

// TTL tra thoi gian song cua refresh token.
func (r *RefreshTokenIssuer) TTL() time.Duration { return r.ttl }

// SetTTL dat thoi gian song cua refresh token.
//
// Dung khi cau hinh tu moi truong can thay doi thoi gian song mac dinh.
func (r *RefreshTokenIssuer) SetTTL(ttl time.Duration) {
	if ttl > 0 {
		r.ttl = ttl
	}
}

// RefreshTokenTTL tra thoi gian song cua refresh token cua service.
//
// Tầng transport dung de dat cookie `Max-Age` cho khop voi han cua token.
func (s *Service) RefreshTokenTTL() time.Duration {
	return s.refreshTokens.TTL()
}

// SetRefreshTokenTTL dat thoi gian song cua refresh token.
func (s *Service) SetRefreshTokenTTL(ttl time.Duration) {
	s.refreshTokens.SetTTL(ttl)
}

// Issue sinh mot cap refresh token moi.
//
// Tra ve secret (chuoi cho client) va hash cua no (luu o database).
func (r *RefreshTokenIssuer) Issue() (secret string, hash string, err error) {
	buf := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("sinh refresh token: %w", err)
	}
	secret = base64.RawURLEncoding.EncodeToString(buf)
	return secret, HashRefreshToken(secret), nil
}

// HashRefreshToken tinh hash SHA-256 cua secret refresh token.
//
// Dung hex de luu trong cot CHAR(64).
func HashRefreshToken(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// RandomID sinh mot UUID ngau nhien de lam dinh danh family.
//
// Dung crypto/rand de sinh 16 byte roi dinh dang UUID v4. Family ID khong
// phai UUID trong database thi cung duoc, nhung dung UUID de nhat quan voi
// quy uoc chung cua he thong.
func RandomID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("sinh dinh danh: %w", err)
	}
	// Dat bit version 4 va bien bien theo RFC 4122.
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16]), nil
}

// CapRefreshToken cap refresh token moi cho mot nguoi dung va thiet bi.
//
// Token moi luon tao ra family rieng. Khi xoay vong, family duoc giu nguyen.
// tokenVersion la so thu tu phien luc cap: dung de kiem tra khi lam moi.
//
// Han cua refresh token lay tu cau hinh phien (`session_settings`), nen thay
// doi cau hinh co hieu luc ngay voi cac phien moi ma khong can khoi dong lai
// service.
func (s *Service) CapRefreshToken(
	ctx context.Context, user domain.User, deviceID, userAgent, ip string,
) (string, error) {
	if deviceID == "" {
		return "", fmt.Errorf("cap refresh token: %w", domain.ErrInvalidInput)
	}
	secret, hash, err := s.refreshTokens.Issue()
	if err != nil {
		return "", err
	}
	familyID, err := RandomID()
	if err != nil {
		return "", err
	}
	now := s.clock.Now().UTC()
	tok := domain.RefreshToken{
		UserID:       user.ID,
		FamilyID:     familyID,
		DeviceID:     deviceID,
		TokenHash:    hash,
		TokenVersion: user.TokenVersion,
		ExpiresAt:    now.Add(s.staffSessionTTL(ctx)),
		UserAgent:    userAgent,
		IPAddress:    ip,
		CreatedAt:    now,
	}
	if err := s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.InsertRefreshToken(ctx, tok)
	}); err != nil {
		return "", fmt.Errorf("cap refresh token: %w", err)
	}
	return secret, nil
}

// XoayVongRefreshToken doi mot refresh token cu thanh cap moi.
//
// Tra ve secret moi va ho so chu so sanh san. Neu token da duoc dung truoc do,
// nghia la bi copy, nen ca family bi thu hoi va tra loi.
func (s *Service) XoayVongRefreshToken(
	ctx context.Context, secret, deviceID, userAgent, ip string,
) (string, domain.User, error) {
	hash := HashRefreshToken(secret)
	now := s.clock.Now().UTC()

	var (
		newSecret string
		newUser   domain.User
		dungLai   bool
		familyID  string
	)
	err := s.repo.WithTx(ctx, func(tx Tx) error {
		existing, err := tx.GetRefreshTokenByHash(ctx, hash, true)
		if err != nil {
			return err
		}
		familyID = existing.FamilyID
		// Token da dung: dau hieu bi copy.
		//
		// Chi danh dau `dungLai` o day. Viec thu hoi ca family phai chay o
		// transaction RIENG sau khi transaction hien tai rollback — neu chay
		// cung transaction va tra loi, `WithTx` se rollback, bay gio thu hoi
		// bi xoa mat va token cu van dung duoc.
		if !existing.UsedAt.IsZero() {
			dungLai = true
			return fmt.Errorf("refresh token da dung: %w", ErrRefreshTokenInvalid)
		}
		if !existing.RevokedAt.IsZero() || !now.Before(existing.ExpiresAt) {
			return fmt.Errorf("refresh token: %w", ErrRefreshTokenInvalid)
		}
		// Token khong thuoc ve thiet bi nay.
		if existing.DeviceID != deviceID {
			return fmt.Errorf("refresh token khong thuoc ve thiet bi nay: %w", ErrRefreshTokenInvalid)
		}
		// Ho so phai con ACTIVE va so thu tu phien phai khop.
		user, err := tx.GetUser(ctx, existing.UserID, false)
		if err != nil {
			return err
		}
		if user.Status != domain.StatusActive {
			return fmt.Errorf("ho so khong con hoat dong: %w", domain.ErrForbidden)
		}
		if user.TokenVersion != existing.TokenVersion {
			return fmt.Errorf("refresh token da bi thu hoi: %w", ErrRefreshTokenInvalid)
		}

		newSecret, _, err = s.refreshTokens.Issue()
		if err != nil {
			return err
		}
		// Han cua refresh token moi lay tu cau hinh phien hien tai. Token
		// dang xoay vong giu nguyen han cua no, nen phien dang chay khong bi
		// rut ngan khi admin doi cau hinh.
		replacement := domain.RefreshToken{
			UserID:       existing.UserID,
			FamilyID:     existing.FamilyID,
			DeviceID:     existing.DeviceID,
			TokenHash:    HashRefreshToken(newSecret),
			TokenVersion: existing.TokenVersion,
			ExpiresAt:    now.Add(s.staffSessionTTL(ctx)),
			UserAgent:    userAgent,
			IPAddress:    ip,
			CreatedAt:    now,
		}
		if err := tx.InsertRefreshToken(ctx, replacement); err != nil {
			return err
		}
		if err := tx.MarkRefreshTokenUsed(ctx, existing.ID, replacement.TokenHash, now); err != nil {
			return err
		}
		newUser = user
		return nil
	})
	if err != nil {
		if dungLai {
			// Thu hoi ca ho phien trong transaction rieng. Transaction tren
			// da rollback, nen phai chay lai tu dau.
			//
			// Day la lop bao ve thu hai: ke ca khi attacker co secret cu, sau
			// khi bi phat hien thi ca chuoi token cua người dùng cung chet.
			if revErr := s.thuHoiFamily(ctx, familyID, now); revErr != nil {
				s.logger.Error("không thu hồi được họ phiên refresh token khi phát hiện dùng lại",
					"family_id", familyID, "error", revErr)
			}
			return "", domain.User{}, fmt.Errorf("refresh token bi dùng lại, đã thu hồi phiên: %w", ErrRefreshTokenInvalid)
		}
		return "", domain.User{}, err
	}
	return newSecret, newUser, nil
}

// thuHoiFamily thu hoi ca ho phien refresh token trong transaction rieng.
func (s *Service) thuHoiFamily(ctx context.Context, familyID string, now time.Time) error {
	if familyID == "" {
		return nil
	}
	return s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.RevokeRefreshTokenFamily(ctx, familyID, now)
	})
}

// ThuHoiRefreshTokenTheoUser thu hoi moi refresh token cua mot nguoi dung.
//
// Dung khi nhan su nghi viec: phien tren thiet bi do phai chet ngay.
func (s *Service) ThuHoiRefreshTokenTheoUser(ctx context.Context, userID string) error {
	now := s.clock.Now().UTC()
	if err := s.repo.WithTx(ctx, func(tx Tx) error {
		return tx.RevokeRefreshTokensByUser(ctx, userID, now)
	}); err != nil {
		return fmt.Errorf("thu hoi refresh token: %w", err)
	}
	return nil
}

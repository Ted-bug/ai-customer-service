package auth

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/aics/ai-customer-service/internal/ctxutil/authctx"
	"github.com/aics/ai-customer-service/internal/domain"
	"github.com/aics/ai-customer-service/internal/pkg/idgen"
	"github.com/aics/ai-customer-service/internal/pkg/trace"
	"github.com/aics/ai-customer-service/internal/port"
)

// 鉴权相关的领域错误，接口层据此映射 HTTP 状态码。
var (
	// ErrInvalidCredentials 账号不存在、密码错误或令牌无效/过期。
	ErrInvalidCredentials = errors.New("账号或密码不正确")
	// ErrUsernameTaken 用户名已被占用（用户名全局唯一）。
	ErrUsernameTaken = errors.New("用户名已被占用")
	// ErrUserDisabled 账号被停用。
	ErrUserDisabled = errors.New("账号已停用，请联系管理员")
	// ErrTenantDisabled 账号所属企业被停用。
	ErrTenantDisabled = errors.New("企业已停用，请联系管理员")
)

// InputError 参数校验错误，接口层返回 400 并展示具体原因。
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

var usernamePattern = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

// RegisterInput 注册参数：注册即创建企业，注册人成为该企业管理员。
type RegisterInput struct {
	CompanyName string
	Username    string
	Password    string
	DisplayName string
}

// Result 登录/注册成功后的返回内容。
type Result struct {
	Token     string         `json:"token"`
	ExpiresAt time.Time      `json:"expiresAt"`
	User      *domain.User   `json:"user"`
	Tenant    *domain.Tenant `json:"tenant"`
}

// Service 账号与登录态服务。
type Service struct {
	users   port.UserRepository
	tokens  port.AuthTokenRepository
	tenants port.TenantRepository
	logger  *slog.Logger
	// provision 注册成功后为新企业初始化数据，构造时注入，创建后不可替换。
	provision func(ctx context.Context, tenantID string) error
}

// NewService 创建账号服务。
func NewService(
	users port.UserRepository,
	tokens port.AuthTokenRepository,
	tenants port.TenantRepository,
	logger *slog.Logger,
	provisioners ...func(ctx context.Context, tenantID string) error,
) *Service {
	var provision func(ctx context.Context, tenantID string) error
	if len(provisioners) > 0 {
		provision = provisioners[0]
	}
	return &Service{users: users, tokens: tokens, tenants: tenants, logger: logger, provision: provision}
}

// Register 注册企业管理员账号，并签发登录令牌。
func (s *Service) Register(ctx context.Context, in RegisterInput) (*Result, error) {
	company := strings.TrimSpace(in.CompanyName)
	username := strings.ToLower(strings.TrimSpace(in.Username))
	display := strings.TrimSpace(in.DisplayName)
	switch {
	case company == "":
		return nil, &InputError{Message: "企业名称不能为空"}
	case len([]rune(company)) > 64:
		return nil, &InputError{Message: "企业名称不能超过 64 个字符"}
	case !usernamePattern.MatchString(username):
		return nil, &InputError{Message: "用户名需为 3-32 位小写字母、数字或下划线"}
	case len([]rune(in.Password)) < 8:
		return nil, &InputError{Message: "密码至少 8 位"}
	case len(in.Password) > 128:
		return nil, &InputError{Message: "密码不能超过 128 位"}
	case !passwordHasLetterAndDigit(in.Password):
		return nil, &InputError{Message: "密码需同时包含字母和数字"}
	case len([]rune(display)) > 32:
		return nil, &InputError{Message: "显示名不能超过 32 个字符"}
	}

	if _, err := s.users.GetByUsername(ctx, username); err == nil {
		return nil, ErrUsernameTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}

	now := time.Now()
	tenantID := idgen.New("tenant")
	tenant := &domain.Tenant{
		ID:        tenantID,
		Name:      company,
		Code:      "T" + strings.ToUpper(idgen.Short()),
		Status:    domain.TenantActive,
		Remark:    "自助注册企业",
		CreatedAt: now,
		UpdatedAt: now,
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	if display == "" {
		display = username
	}
	user := &domain.User{
		ID:           idgen.New("usr"),
		TenantID:     tenantID,
		Username:     username,
		PasswordHash: hash,
		DisplayName:  display,
		Role:         domain.RoleOwner,
		Status:       domain.UserActive,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	// 建企业与建管理员在同一事务内完成，任一失败都不会留下半成品。
	if err := s.tenants.CreateWithOwner(ctx, tenant, user); err != nil {
		// 并发注册同一用户名时由唯一约束兜底，转换为业务错误。
		if _, getErr := s.users.GetByUsername(ctx, username); getErr == nil {
			return nil, ErrUsernameTaken
		}
		return nil, err
	}
	if s.provision != nil {
		if err := s.provision(ctx, tenantID); err != nil {
			trace.Logger(ctx, s.logger).Warn("初始化新企业演示数据失败", "tenantId", tenantID, "error", err)
		}
	}
	result, err := s.issue(ctx, user, tenant)
	if err != nil {
		return nil, err
	}
	trace.Logger(ctx, s.logger).Info("用户注册成功",
		"userId", user.ID, "tenantId", tenantID, "username", user.Username)
	return result, nil
}

func passwordHasLetterAndDigit(password string) bool {
	var hasLetter, hasDigit bool
	for _, r := range password {
		switch {
		case r >= '0' && r <= '9':
			hasDigit = true
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			hasLetter = true
		}
	}
	return hasLetter && hasDigit
}

// Login 校验账号密码并签发登录令牌。
func (s *Service) Login(ctx context.Context, username, password string) (*Result, error) {
	logger := trace.Logger(ctx, s.logger)
	username = strings.ToLower(strings.TrimSpace(username))
	if username == "" || password == "" {
		return nil, ErrInvalidCredentials
	}
	user, err := s.users.GetByUsername(ctx, username)
	if errors.Is(err, domain.ErrNotFound) {
		logger.Warn("登录失败：账号不存在", "username", username)
		return nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, err
	}
	if !VerifyPassword(password, user.PasswordHash) {
		logger.Warn("登录失败：密码错误", "username", username, "userId", user.ID)
		return nil, ErrInvalidCredentials
	}
	if user.Status != domain.UserActive {
		logger.Warn("登录失败：账号已停用", "username", username, "userId", user.ID)
		return nil, ErrUserDisabled
	}
	tenant, err := s.tenants.Get(ctx, user.TenantID)
	if errors.Is(err, domain.ErrNotFound) || (err == nil && tenant.Status != domain.TenantActive) {
		logger.Warn("登录失败：企业不可用", "username", username, "tenantId", user.TenantID)
		return nil, ErrTenantDisabled
	}
	if err != nil {
		return nil, err
	}
	// 初始化曾失败的企业在下次登录时自动重试，不阻断登录。
	if s.provision != nil {
		if err := s.provision(ctx, tenant.ID); err != nil {
			logger.Warn("重试企业初始化失败", "tenantId", tenant.ID, "error", err)
		}
	}
	result, err := s.issue(ctx, user, tenant)
	if err != nil {
		return nil, err
	}
	logger.Info("用户登录成功", "userId", user.ID, "tenantId", tenant.ID, "username", user.Username)
	return result, nil
}

// Logout 撤销指定令牌。
func (s *Service) Logout(ctx context.Context, tokenHash string) error {
	if strings.TrimSpace(tokenHash) == "" {
		return nil
	}
	if err := s.tokens.Delete(ctx, tokenHash); err != nil {
		return err
	}
	trace.Logger(ctx, s.logger).Info("用户登出", "userId", authctx.UserID(ctx))
	return nil
}

// Authenticate 校验 Bearer 令牌，返回其对应的用户、令牌与企业。
func (s *Service) Authenticate(ctx context.Context, rawToken string) (*domain.User, *domain.AuthToken, *domain.Tenant, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, nil, nil, ErrInvalidCredentials
	}
	hash := HashToken(rawToken)
	token, err := s.tokens.Get(ctx, hash)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if token.Expired(time.Now()) {
		_ = s.tokens.Delete(ctx, hash)
		return nil, nil, nil, ErrInvalidCredentials
	}
	user, err := s.users.Get(ctx, token.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, nil, ErrInvalidCredentials
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if user.Status != domain.UserActive {
		return nil, nil, nil, ErrUserDisabled
	}
	tenant, err := s.tenants.Get(ctx, user.TenantID)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, nil, nil, ErrTenantDisabled
	}
	if err != nil {
		return nil, nil, nil, err
	}
	if tenant.Status != domain.TenantActive {
		return nil, nil, nil, ErrTenantDisabled
	}
	return user, token, tenant, nil
}

// issue 生成并落库登录令牌。
func (s *Service) issue(ctx context.Context, user *domain.User, tenant *domain.Tenant) (*Result, error) {
	raw, hash, err := NewToken()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	token := &domain.AuthToken{
		TokenHash: hash,
		UserID:    user.ID,
		ExpiresAt: now.Add(TokenTTL),
		CreatedAt: now,
	}
	if err := s.tokens.Create(ctx, token); err != nil {
		return nil, err
	}
	return &Result{Token: raw, ExpiresAt: token.ExpiresAt, User: user, Tenant: tenant}, nil
}

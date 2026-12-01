package utils

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/types"
)

const (
	// jwtSessionTTL 未勾选「自动登录」时的有效期（1 天）
	jwtSessionTTL = 24 * time.Hour
	// jwtRememberTTL 勾选「自动登录」时的有效期（7 天免登录）
	jwtRememberTTL = 7 * 24 * time.Hour
	// jwtSecretFileName 保存随机生成的签名密钥的文件名（放在数据目录里）：
	// 之前每次启动都随机生成，重启后所有 token 立即失效，7 天免登录形同虚设
	jwtSecretFileName = "jwt-secret"
)

// RandomJWTKey 生成一个随机密钥
func RandomJWTKey() string {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		logger.LogError("生成随机密钥失败: %v", err)
		return "fallback_secret_key_12345"
	}
	return hex.EncodeToString(bytes)
}

// jwtSecret 签名密钥：优先 NAV_JWT_SECRET，其次数据目录里的 jwt-secret 文件，最后才是内存随机值
var jwtSecret []byte

func init() {
	jwtSecret = loadJWTSecret()
}

// loadJWTSecret 读取（或生成并保存）JWT 签名密钥，保证重启后已登录的用户不用重新登录
func loadJWTSecret() []byte {
	if env := os.Getenv("NAV_JWT_SECRET"); env != "" {
		logger.LogInfo("jwtSecret 来自环境变量 NAV_JWT_SECRET")
		return []byte(env)
	}
	// go run / go test 的可执行文件在临时目录里，数据目录不稳定，用内存随机密钥即可
	if exeDir() == "" {
		logger.LogInfo("jwtSecret 已随机生成（临时构建，重启后旧登录态失效）")
		return []byte(RandomJWTKey())
	}
	path := filepath.Join(DataDir(), jwtSecretFileName)
	if data, err := os.ReadFile(path); err == nil {
		if secret := strings.TrimSpace(string(data)); len(secret) >= 32 {
			return []byte(secret)
		}
	}
	// 注意：这里故意不打印密钥本身。之前版本会把密钥打到日志里，
	// 任何能看到日志的人都能伪造任意管理员 JWT，等同于密钥泄露
	secret := RandomJWTKey()
	PathExistsOrCreate(DataDir())
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		logger.LogError("保存 jwtSecret 失败（重启后需要重新登录）: %s", err)
		return []byte(secret)
	}
	logger.LogInfo("jwtSecret 已生成并保存到 %s（重启后登录态仍然有效）", path)
	return []byte(secret)
}

// SignJWT 为用户签名一个 JWT：remember 为 true 时 7 天免登录，否则 1 天
func SignJWT(user types.User, remember bool) (string, error) {
	ttl := jwtSessionTTL
	if remember {
		ttl = jwtRememberTTL
	}
	claims := jwt.MapClaims{
		"name": user.Name,
		"id":   user.Id,
		"exp":  time.Now().Add(ttl).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(jwtSecret)
}

// SignJWTForAPI 为 API Token 签名一个 JWT
func SignJWTForAPI(tokenName string, tokenId int) (string, error) {
	claims := jwt.MapClaims{
		"name": tokenName,
		"id":   tokenId,
		"exp":  time.Now().Add(time.Hour * 24 * 365 * 100).Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(jwtSecret)
}

// ParseJWT 解析并校验 JWT
func ParseJWT(tokenString string) (*jwt.Token, error) {
	return jwt.Parse(tokenString, func(token *jwt.Token) (interface{}, error) {
		return jwtSecret, nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
}

// IsLogin 判断当前请求是否已登录
func IsLogin(c *gin.Context) bool {
	rawToken := c.Request.Header.Get("Authorization")
	if rawToken == "" {
		return false
	}
	token, err := ParseJWT(rawToken)
	return err == nil && token.Valid
}

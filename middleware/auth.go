package middleware

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/nickkk333/nav/database"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// loginRateLimit 登录限流：防暴力破解，单 IP 连续失败 N 次后锁定一段时间
// 计数只统计失败（成功即清零），内存保存（重启清空，单机部署够用）
// 限制：N 次失败后锁定 T 分钟，默认 10 次 / 10 分钟
const (
	loginMaxFails   = 10
	loginLockPeriod = 10 * time.Minute
)

type loginFailRecord struct {
	fails int
	until time.Time
}

var (
	loginFailMu      sync.Mutex
	loginFailRecords = make(map[string]*loginFailRecord)
)

// LoginRateLimit 放在 /api/login 上的限流中间件：失败计数超限时直接 429，不再进 handler 查库
// 计数与清零由 handler 在登录结果确定后调用 LoginFail / LoginSuccess
func LoginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		loginFailMu.Lock()
		rec, ok := loginFailRecords[ip]
		if !ok {
			rec = &loginFailRecord{}
			loginFailRecords[ip] = rec
		}
		locked := rec.fails >= loginMaxFails && time.Now().Before(rec.until)
		loginFailMu.Unlock()
		if locked {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"success":      false,
				"errorMessage": "登录失败次数过多，请稍后再试",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// LoginFail 记录一次登录失败（用户名不存在 / 密码错误都算）：达到上限后锁定一段时间
func LoginFail(c *gin.Context) {
	ip := c.ClientIP()
	loginFailMu.Lock()
	defer loginFailMu.Unlock()
	rec, ok := loginFailRecords[ip]
	if !ok {
		rec = &loginFailRecord{}
		loginFailRecords[ip] = rec
	}
	// 锁定期已过则重新计数，避免一次锁定永久累加
	if !rec.until.IsZero() && time.Now().After(rec.until) {
		rec.fails = 0
		rec.until = time.Time{}
	}
	rec.fails++
	if rec.fails >= loginMaxFails {
		rec.until = time.Now().Add(lockPeriodForFails(rec.fails))
	}
}

// lockPeriodForFails 锁定时间：达到上限后 10 分钟，之后每多失败一次叠加（上限 1 小时），防止持续爆破
func lockPeriodForFails(fails int) time.Duration {
	extra := time.Duration(fails-loginMaxFails) * lockPeriodStep
	if extra > lockPeriodMaxExtra {
		extra = lockPeriodMaxExtra
	}
	return loginLockPeriod + extra
}

const (
	lockPeriodStep     = 10 * time.Minute
	lockPeriodMaxExtra = 50 * time.Minute
)

// LoginSuccess 登录成功后清零该 IP 的失败计数
func LoginSuccess(c *gin.Context) {
	ip := c.ClientIP()
	loginFailMu.Lock()
	defer loginFailMu.Unlock()
	delete(loginFailRecords, ip)
}

// JWTMiddleware 登录校验：除登录 / 登出外的所有接口都要经过它。
// 凭证按顺序取：Authorization 头（登录 JWT 或 API Token）→ GET / HEAD 请求的 Cookie。
// Cookie 只用于 <img>/<a> 直接引用的图片与附件（浏览器不会给它们带 Authorization 头）；
// 写操作仍然只认请求头，避免其他网站借助 Cookie 冒用登录态
func JWTMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := requestToken(c)
		if rawToken == "" {
			unauthorized(c)
			return
		}

		// API Token：按 Token 所属用户解析身份，之后所有接口都以该用户身份操作，只能访问该用户有权访问的数据。
		// Token 由「服务端密钥 + 用户唯一识别码」派生的密钥签名，用户不存在或识别码对不上时拒绝
		if _, ownerID, ok := database.GetApiTokenOwner(rawToken); ok {
			owner, exist := database.GetUserByID(ownerID)
			if !exist || !utils.VerifyAPIToken(rawToken, owner.UniqueCode, owner.Role == types.RoleAdmin) {
				unauthorized(c)
				return
			}
			setActor(c, owner)
			c.Next()
			return
		}

		// 登录态 JWT
		token, err := utils.ParseJWT(rawToken)
		if err != nil {
			unauthorized(c)
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		// 被停用的 API Token 不能再当成登录态使用
		if !ok || !token.Valid || utils.IsAPIToken(claims) {
			unauthorized(c)
			return
		}
		// 用户必须仍然存在：角色、用户名都以数据库为准（改名后旧登录态也能继续用）
		user, exist := database.GetUserByID(claimInt(claims["id"]))
		if !exist {
			unauthorized(c)
			return
		}
		setActor(c, user)
		c.Next()
	}
}

// OptionalAuth 已登录时解析出操作者，未登录也放行（供只需要「登录后按用户返回」的公开接口使用）
func OptionalAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := requestToken(c)
		if rawToken == "" {
			c.Next()
			return
		}
		token, err := utils.ParseJWT(rawToken)
		if err == nil && token.Valid {
			if claims, ok := token.Claims.(jwt.MapClaims); ok && !utils.IsAPIToken(claims) {
				if user, exist := database.GetUserByID(claimInt(claims["id"])); exist {
					setActor(c, user)
				}
			}
		}
		c.Next()
	}
}

// requestToken 取出请求里的凭证：优先 Authorization 头；没有时 GET / HEAD 请求允许用登录 Cookie
func requestToken(c *gin.Context) string {
	if raw := c.GetHeader("Authorization"); raw != "" {
		return raw
	}
	if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
		if value, err := c.Cookie(utils.AuthCookieName); err == nil && value != "" {
			return value
		}
	}
	return ""
}

// setActor 把用户写入请求上下文，后续接口用 Actor 取用
func setActor(c *gin.Context, user types.User) {
	actor := types.Actor{UserID: user.Id, Name: user.Name, IsAdmin: user.Role == types.RoleAdmin}
	c.Set("uid", user.Id)
	c.Set("username", user.Name)
	c.Set("isAdmin", actor.IsAdmin)
	c.Set("actor", actor)
}

// Actor 取出当前请求的操作者（经过 JWTMiddleware 之后才有值）
func Actor(c *gin.Context) types.Actor {
	if value, ok := c.Get("actor"); ok {
		if actor, ok := value.(types.Actor); ok {
			return actor
		}
	}
	return types.Actor{UserID: c.GetInt("uid"), Name: c.GetString("username"), IsAdmin: c.GetBool("isAdmin")}
}

// IsAuthenticated 当前请求是否已登录
func IsAuthenticated(c *gin.Context) bool {
	return c.GetInt("uid") > 0
}

// RequireAdmin 只允许管理员访问（用户管理等）
func RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !c.GetBool("isAdmin") {
			c.JSON(http.StatusForbidden, gin.H{
				"success":      false,
				"errorMessage": "仅管理员可操作",
			})
			c.Abort()
			return
		}
		c.Next()
	}
}

// claimInt JWT 的数值 claim 解析出来默认是 float64
func claimInt(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case float32:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return 0
}

func unauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{
		"success":      false,
		"errorMessage": "未登录或登录已过期",
	})
	c.Abort()
}

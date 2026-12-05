package middleware

import (
	"encoding/json"
	"fmt"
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

// JWTMiddleware 校验 JWT，同时兼容之前签发的 API Token
func JWTMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := c.Request.Header.Get("Authorization")
		if rawToken == "" {
			unauthorized(c)
			return
		}

		// API Token：按 Token 的 owner_id 解析成对应用户（0 = admin），
		// 之后所有接口都以该用户身份操作，不能越权访问别人的数据。
		// 普通用户的 Token 必须与该用户的唯一识别码绑定（生成时写入派生值），防止拿别人的 Token 冒用。
		if tokenID, ownerID, tokenName, ok := database.GetApiTokenOwner(rawToken); ok {
			if ownerID > 0 {
				user, exist := database.GetUserByID(ownerID)
				if !exist || !utils.ValidateAPITokenCode(rawToken, user.UniqueCode, tokenID) {
					unauthorized(c)
					return
				}
			}
			setActor(c, ownerID, tokenName)
			if c.IsAborted() {
				return
			}
			c.Next()
			return
		}

		// 解析并校验 JWT
		token, err := utils.ParseJWT(rawToken)
		if err != nil {
			unauthorized(c)
			return
		}
		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok || !token.Valid {
			unauthorized(c)
			return
		}
		uid := claimInt(claims["id"])
		if uid <= 0 {
			unauthorized(c)
			return
		}
		setActor(c, uid, fmt.Sprint(claims["name"]))
		if c.IsAborted() {
			return
		}
		c.Next()
	}
}

// setActor 解析用户 id 对应的角色并写入上下文：
// uid=0 视为 admin；其他 id 查库确认用户仍然存在（用户名/角色以库为准，改名后旧 token 也能用）
func setActor(c *gin.Context, uid int, tokenName string) {
	isAdmin := uid == 0
	name := tokenName
	if uid == 0 {
		// owner_id=0 的 API Token 代表 admin：解析成真实管理员账号，
		// 这样用户信息、Token 列表等按 uid 工作的接口也能正常使用
		if admin, ok := database.GetFirstAdmin(); ok {
			uid = admin.Id
			name = admin.Name
		}
	} else {
		user, ok := database.GetUserByID(uid)
		if !ok {
			unauthorized(c)
			return
		}
		isAdmin = user.Role == "admin"
		name = user.Name
	}
	c.Set("uid", uid)
	c.Set("username", name)
	c.Set("isAdmin", isAdmin)
	c.Set("actor", types.Actor{UserID: uid, Name: name, IsAdmin: isAdmin})
}

// claimInt JWT 的数值 claim 解析出来可能是 float64，也可能是 json.Number/int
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

// ActorFromContext 取出当前请求的操作者（未登录时返回 zero 值）
func ActorFromContext(c *gin.Context) types.Actor {
	if actor, ok := c.Get("actor"); ok {
		if a, ok := actor.(types.Actor); ok {
			return a
		}
	}
	return types.Actor{UserID: c.GetInt("uid"), Name: c.GetString("username"), IsAdmin: c.GetBool("isAdmin")}
}

// RequireAdmin 只允许 admin 访问（用户管理、共享数据的 hide 等）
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

func unauthorized(c *gin.Context) {
	c.JSON(http.StatusUnauthorized, gin.H{
		"success":      false,
		"errorMessage": "未登录",
	})
	c.Abort()
}

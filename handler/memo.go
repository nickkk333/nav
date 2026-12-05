package handler

import (
	"mime"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/nickkk333/nav/logger"
	"github.com/nickkk333/nav/middleware"
	"github.com/nickkk333/nav/service"
	"github.com/nickkk333/nav/types"
	"github.com/nickkk333/nav/utils"
)

// ==================== 便签 ====================

// GetMemoHandler 获取便签（登录后可读：便签是私人数据，未登录返回 401 由前台引导登录）
func GetMemoHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    service.GetMemo(middleware.Actor(c).UserID),
	})
}

// SaveMemoHandler 保存便签（整体覆盖，空内容也允许保存，即清空）
func SaveMemoHandler(c *gin.Context) {
	var data types.SaveMemoDto
	if err := c.ShouldBindJSON(&data); err != nil {
		utils.CheckErr(err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "便签已保存",
		"data":    service.SaveMemo(middleware.Actor(c).UserID, data.Content, data.Mode),
	})
}

// GetMemoVersionsHandler 获取便签历史版本
func GetMemoVersionsHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    service.GetMemoVersions(middleware.Actor(c).UserID),
	})
}

// RestoreMemoVersionHandler 按版本 id 恢复便签
func RestoreMemoVersionHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	memo, ok := service.RestoreMemoVersion(middleware.Actor(c).UserID, id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "该版本不存在",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "已恢复该版本",
		"data":    memo,
	})
}

// DeleteMemoVersionHandler 删除某条便签历史版本
func DeleteMemoVersionHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "无效的ID",
		})
		return
	}
	service.DeleteMemoVersion(middleware.Actor(c).UserID, id)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "版本已删除",
	})
}

// ==================== 便签附件 ====================

// UploadMemoFileHandler 上传便签附件（图片 / 文档），表单字段名为 file。
// 返回可访问地址与原始文件名：图片在前台内联显示，其它文件显示「图标 + 文件名」卡片
func UploadMemoFileHandler(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		logger.LogError("解析便签附件失败: %s", err)
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": "请选择要上传的文件",
		})
		return
	}
	result, err := service.SaveMemoFile(middleware.Actor(c).UserID, fileHeader)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"success":      false,
			"errorMessage": err.Error(),
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "上传成功",
		"data": gin.H{
			"name":     result.Name,
			"url":      result.Url,
			"original": result.Original,
			"size":     result.Size,
			"isImage":  result.IsImage,
		},
	})
}

// GetMemoFileHandler 输出当前登录用户的便签附件。
// 附件是用 <img>/<a> 直接引用的，浏览器不会带上 Authorization 头，所以这个接口靠登录时写入的 Cookie 鉴权
// （只对 GET 请求接受 Cookie，见 middleware.JWTMiddleware）；未登录返回 401。
// 只在该用户自己的数据目录里找附件，不同用户的便签附件互相隔离
// 文档附件按内联返回，浏览器在新标签页直接预览（无需下载）；
// 会被浏览器当页面/脚本执行的类型（html/svg/js 等）仍按下载返回，避免脚本执行风险
func GetMemoFileHandler(c *gin.Context) {
	name := c.Param("name")
	// 只在当前用户的数据目录里找附件，不会读到其他用户的便签附件
	path, ok := service.GetMemoFilePath(middleware.Actor(c).UserID, name)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{
			"success":      false,
			"errorMessage": "文件不存在",
		})
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "no-cache")
	if !service.IsMemoImageName(name) {
		disposition := "inline"
		if service.IsMemoScriptName(name) {
			disposition = "attachment"
		}
		// 文件名里带中文等非 ASCII 字符时 FormatMediaType 会自动按 RFC 2231 编码
		c.Header("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{
			"filename": service.MemoFileDownloadName(name),
		}))
	}
	c.File(path)
}

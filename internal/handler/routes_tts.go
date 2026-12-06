package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/nowen-reader/nowen-reader/internal/middleware"
)

func registerTTSRoutes(api *gin.RouterGroup) {
	tts := NewTTSHandler()

	// 所有登录用户：查询状态、列出音色、合成（是否可用由 TTS 配置决定）
	ttsRead := api.Group("/tts")
	ttsRead.Use(middleware.AuthRequired())
	{
		ttsRead.GET("/status", tts.Status)
		ttsRead.GET("/voices", tts.Voices)
		ttsRead.POST("/synthesize", tts.Synthesize)
	}

	// 管理员：配置（Key 脱敏）、连接测试/试听、缓存管理
	ttsAdmin := api.Group("/tts")
	ttsAdmin.Use(middleware.AdminRequired())
	{
		ttsAdmin.GET("/config", tts.GetConfig)
		ttsAdmin.PUT("/config", tts.UpdateConfig)
		ttsAdmin.POST("/test", tts.Test)
		ttsAdmin.GET("/cache", tts.CacheStats)
		ttsAdmin.DELETE("/cache", tts.ClearCache)
	}
}

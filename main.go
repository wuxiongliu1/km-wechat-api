package main

import (
	"context"
	"log"
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	r := gin.Default()
	log.SetOutput(gin.DefaultWriter)

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
		})
	})

	cfg := WeChatConfig{
		Token:          os.Getenv("WECHAT_TOKEN"),
		AppID:          os.Getenv("WECHAT_APP_ID"),
		EncodingAESKey: os.Getenv("WECHAT_AES_KEY"),
	}

	if cfg.Token == "" || cfg.AppID == "" || cfg.EncodingAESKey == "" {
		log.Println("warning: WECHAT_TOKEN, WECHAT_APP_ID, WECHAT_AES_KEY are required for /wechat/callback")
	} else {
		log.Println("wechat callback config loaded")
	}

	fnsCfgPath := sanitizeConfigPath(configFileEnv())
	fnsCfg, err := loadFastNoteSyncConfigFromFile(fnsCfgPath)
	if err != nil {
		log.Printf("warning: load fast note sync config failed from %s: %v", fnsCfgPath, err)
	}
	fnsClient := newFastNoteSyncClient(fnsCfg)
	if fnsClient == nil {
		log.Printf("warning: fast note sync is disabled; configure %s", fnsCfgPath)
	} else {
		log.Printf("fast note sync config loaded from %s", fnsCfgPath)
		if err := fnsClient.VerifyToken(context.Background()); err != nil {
			log.Printf("warning: fast note sync startup token verify failed: %v", err)
		} else {
			log.Println("fast note sync startup token verified")
		}
	}

	registerWeChatRoutes(r, cfg, fnsClient)

	if err := r.Run(":80"); err != nil {
		panic(err)
	}
}

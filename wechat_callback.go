package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type WeChatConfig struct {
	Token          string
	AppID          string
	EncodingAESKey string
}

type wechatEncryptedRequest struct {
	XMLName xml.Name `xml:"xml"`
	Encrypt string   `xml:"Encrypt"`
}

type wechatEncryptedResponse struct {
	XMLName      xml.Name `xml:"xml"`
	Encrypt      string   `xml:"Encrypt"`
	MsgSignature string   `xml:"MsgSignature"`
	TimeStamp    string   `xml:"TimeStamp"`
	Nonce        string   `xml:"Nonce"`
}

type wechatMessage struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   int64    `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	MsgID        string   `xml:"MsgId"`
	Event        string   `xml:"Event"`
}

func registerWeChatRoutes(r *gin.Engine, cfg WeChatConfig, fns *fastNoteSyncClient) {
	r.GET("/wechat/callback", func(c *gin.Context) {
		handleWeChatVerify(c, cfg)
	})
	r.POST("/wechat/callback", func(c *gin.Context) {
		handleWeChatMessage(c, cfg, fns)
	})
}

func handleWeChatVerify(c *gin.Context, cfg WeChatConfig) {
	timestamp := c.Query("timestamp")
	nonce := c.Query("nonce")
	signature := c.Query("signature")
	msgSignature := c.Query("msg_signature")
	echostr := c.Query("echostr")

	log.Printf("[wechat verify] remote=%s path=%s token_set=%t appid_set=%t aeskey_set=%t timestamp=%s nonce=%s signature=%s msg_signature=%s echostr_len=%d raw_query=%s",
		c.ClientIP(), c.Request.URL.String(), cfg.Token != "", cfg.AppID != "", cfg.EncodingAESKey != "", timestamp, nonce, signature, msgSignature, len(echostr), c.Request.URL.RawQuery)

	switch {
	case msgSignature != "":
		if !verifyWeChatSignature(cfg.Token, timestamp, nonce, msgSignature, echostr) {
			log.Printf("[wechat verify] secure signature check failed")
			c.String(http.StatusUnauthorized, "")
			return
		}

		plain, err := decryptWeChatMessage(cfg.EncodingAESKey, echostr, cfg.AppID)
		if err != nil {
			log.Printf("[wechat verify] decrypt echostr failed: %v", err)
			c.String(http.StatusBadRequest, "")
			return
		}

		log.Printf("[wechat verify] secure success")
		c.String(http.StatusOK, plain)

	default:
		if !verifyWeChatSignature(cfg.Token, timestamp, nonce, signature, "") {
			log.Printf("[wechat verify] plain signature check failed")
			c.String(http.StatusUnauthorized, "")
			return
		}

		log.Printf("[wechat verify] plain success")
		c.String(http.StatusOK, echostr)
	}
}

func handleWeChatMessage(c *gin.Context, cfg WeChatConfig, fns *fastNoteSyncClient) {
	timestamp := c.Query("timestamp")
	nonce := c.Query("nonce")
	signature := c.Query("signature")
	msgSignature := c.Query("msg_signature")

	log.Printf("[wechat callback] remote=%s path=%s token_set=%t appid_set=%t aeskey_set=%t timestamp=%s nonce=%s signature=%s msg_signature=%s raw_query=%s",
		c.ClientIP(), c.Request.URL.String(), cfg.Token != "", cfg.AppID != "", cfg.EncodingAESKey != "", timestamp, nonce, signature, msgSignature, c.Request.URL.RawQuery)

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		log.Printf("[wechat callback] read body failed: %v", err)
		c.String(http.StatusOK, "success")
		return
	}

	log.Printf("[wechat callback] raw_body_len=%d raw_body=%s", len(body), string(body))

	req, err := parseEncryptedRequest(body)
	if err != nil {
		log.Printf("[wechat callback] parse encrypted xml failed: %v", err)
		c.String(http.StatusOK, "success")
		return
	}

	signToCheck := msgSignature
	if signToCheck == "" {
		signToCheck = signature
	}

	if !verifyWeChatSignature(cfg.Token, timestamp, nonce, signToCheck, req.Encrypt) {
		log.Printf("[wechat callback] signature check failed")
		c.String(http.StatusUnauthorized, "")
		return
	}

	plainXML, err := decryptWeChatMessage(cfg.EncodingAESKey, req.Encrypt, cfg.AppID)
	if err != nil {
		log.Printf("[wechat callback] decrypt message failed: %v", err)
		c.String(http.StatusBadRequest, "")
		return
	}

	log.Printf("[wechat callback] decrypted_xml=%s", truncateForLog(plainXML, 512))

	msg, err := parseWeChatMessage([]byte(plainXML))
	parsed := err == nil
	if err != nil {
		log.Printf("[wechat callback] parse decrypted xml failed: %v", err)
		msg = wechatMessage{}
	}

	noteContent := formatWeChatMessageForNote(msg, plainXML)
	saveErr := error(nil)
	if fns == nil {
		saveErr = fmt.Errorf("fast note sync is not configured")
	} else {
		saveErr = fns.AppendMessage(c.Request.Context(), noteContent)
	}

	replyText := "保存成功"
	if saveErr != nil {
		log.Printf("[wechat callback] fast note sync save failed: %v", saveErr)
		replyText = "保存失败"
	}

	if !parsed {
		c.String(http.StatusOK, "success")
		return
	}

	replyXML := buildWeChatTextReply(msg.FromUserName, msg.ToUserName, replyText)
	encryptedReply, err := encryptWeChatMessage(cfg.EncodingAESKey, replyXML, cfg.AppID)
	if err != nil {
		log.Printf("[wechat callback] encrypt reply failed: %v", err)
		c.String(http.StatusInternalServerError, "")
		return
	}

	resp := wechatEncryptedResponse{
		Encrypt:      encryptedReply,
		MsgSignature: signWeChatSignature(cfg.Token, timestamp, nonce, encryptedReply),
		TimeStamp:    timestamp,
		Nonce:        nonce,
	}

	log.Printf("[wechat callback] response_encrypt_len=%d", len(encryptedReply))
	c.Data(http.StatusOK, "application/xml; charset=utf-8", mustMarshalXML(resp))
}

func parseEncryptedRequest(body []byte) (wechatEncryptedRequest, error) {
	var req wechatEncryptedRequest
	if err := xml.Unmarshal(body, &req); err != nil {
		return wechatEncryptedRequest{}, err
	}
	if req.Encrypt == "" {
		return wechatEncryptedRequest{}, errors.New("missing Encrypt field")
	}
	return req, nil
}

func parseWeChatMessage(body []byte) (wechatMessage, error) {
	var msg wechatMessage
	if err := xml.Unmarshal(body, &msg); err != nil {
		return wechatMessage{}, err
	}
	return msg, nil
}

func buildWeChatTextReply(toUser, fromUser, content string) string {
	return fmt.Sprintf(
		"<xml><ToUserName><![CDATA[%s]]></ToUserName><FromUserName><![CDATA[%s]]></FromUserName><CreateTime>%d</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[%s]]></Content></xml>",
		toUser,
		fromUser,
		time.Now().Unix(),
		safeCDATA(content),
	)
}

func safeCDATA(s string) string {
	return strings.ReplaceAll(s, "]]>", "]]]]><![CDATA[>")
}

func truncateForLog(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}

func signWeChatSignature(token, timestamp, nonce string, extra ...string) string {
	items := []string{token, timestamp, nonce}
	items = append(items, extra...)
	sort.Strings(items)
	sum := sha1.Sum([]byte(strings.Join(items, "")))
	return hex.EncodeToString(sum[:])
}

func verifyWeChatSignature(token, timestamp, nonce, signature string, extra string) bool {
	if token == "" || timestamp == "" || nonce == "" || signature == "" {
		return false
	}

	expected := signWeChatSignature(token, timestamp, nonce, extra)
	return subtleConstantTimeEqual(expected, signature)
}

func decryptWeChatMessage(encodingAESKey, encrypted, appID string) (string, error) {
	key, err := decodeWeChatAESKey(encodingAESKey)
	if err != nil {
		return "", err
	}

	cipherText, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", fmt.Errorf("decode encrypted payload: %w", err)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	if len(cipherText)%aes.BlockSize != 0 {
		return "", errors.New("invalid cipher text length")
	}

	plain := make([]byte, len(cipherText))
	mode := cipher.NewCBCDecrypter(block, key[:aes.BlockSize])
	mode.CryptBlocks(plain, cipherText)

	plain, err = pkcs7Unpad(plain, 32)
	if err != nil {
		return "", err
	}

	if len(plain) < 20 {
		return "", errors.New("decrypted payload too short")
	}

	msgLen := binary.BigEndian.Uint32(plain[16:20])
	if int(20+msgLen) > len(plain) {
		return "", errors.New("invalid message length")
	}

	msg := string(plain[20 : 20+msgLen])
	tailAppID := string(plain[20+msgLen:])
	if appID != "" && tailAppID != appID {
		return "", errors.New("appid mismatch")
	}

	return msg, nil
}

func encryptWeChatMessage(encodingAESKey, message, appID string) (string, error) {
	key, err := decodeWeChatAESKey(encodingAESKey)
	if err != nil {
		return "", err
	}

	random16 := make([]byte, 16)
	if _, err := rand.Read(random16); err != nil {
		return "", err
	}

	buf := bytes.NewBuffer(make([]byte, 0, 16+4+len(message)+len(appID)+32))
	buf.Write(random16)

	length := make([]byte, 4)
	binary.BigEndian.PutUint32(length, uint32(len(message)))
	buf.Write(length)
	buf.WriteString(message)
	buf.WriteString(appID)

	plain := pkcs7Pad(buf.Bytes(), 32)

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	cipherText := make([]byte, len(plain))
	mode := cipher.NewCBCEncrypter(block, key[:aes.BlockSize])
	mode.CryptBlocks(cipherText, plain)

	return base64.StdEncoding.EncodeToString(cipherText), nil
}

func decodeWeChatAESKey(encodingAESKey string) ([]byte, error) {
	if encodingAESKey == "" {
		return nil, errors.New("encoding aes key is required")
	}

	decoded, err := base64.StdEncoding.DecodeString(encodingAESKey + "=")
	if err != nil {
		decoded, err = base64.StdEncoding.DecodeString(encodingAESKey)
		if err != nil {
			return nil, fmt.Errorf("decode aes key: %w", err)
		}
	}

	if len(decoded) != 32 {
		return nil, fmt.Errorf("invalid aes key length: %d", len(decoded))
	}

	return decoded, nil
}

func pkcs7Pad(src []byte, blockSize int) []byte {
	padLen := blockSize - len(src)%blockSize
	if padLen == 0 {
		padLen = blockSize
	}

	pad := bytes.Repeat([]byte{byte(padLen)}, padLen)
	return append(src, pad...)
}

func pkcs7Unpad(src []byte, blockSize int) ([]byte, error) {
	if len(src) == 0 || len(src)%blockSize != 0 {
		return nil, errors.New("invalid padded data")
	}

	padLen := int(src[len(src)-1])
	if padLen == 0 || padLen > blockSize || padLen > len(src) {
		return nil, errors.New("invalid padding")
	}

	for _, b := range src[len(src)-padLen:] {
		if int(b) != padLen {
			return nil, errors.New("invalid padding")
		}
	}

	return src[:len(src)-padLen], nil
}

func mustMarshalXML(v any) []byte {
	out, err := xml.Marshal(v)
	if err != nil {
		return []byte("<xml></xml>")
	}
	return append([]byte(xml.Header), out...)
}

func subtleConstantTimeEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}

	var diff byte
	for i := 0; i < len(a); i++ {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

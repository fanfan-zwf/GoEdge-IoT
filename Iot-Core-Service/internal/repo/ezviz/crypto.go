/*
* 日期: 2026.12.07
* 作者: 范范zwf
* 作用: 萤石 appSecret 的对称加密（AES-256-GCM）。
*
*       密钥只来自 config.EZVIZ.SecretKey：64 位 hex 直接当 32 字节密钥，
*       其他口令一律 SHA-256 派生；密文格式 base64(nonce || ciphertext+tag)。
*       明文只在换取 token 的瞬间存在，禁止写日志 / 响应 / 前端。
 */
package ezviz

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

// Cipher AES-256-GCM 加解密器（进程内复用，无状态）。
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher 由配置口令构造：64 位 hex 视为 32 字节密钥，其余按 SHA-256 派生。
func NewCipher(secret string) (*Cipher, error) {
	raw := strings.TrimSpace(secret)
	if raw == "" {
		return nil, fmt.Errorf("萤石加密密钥未配置（EZVIZ.secretKey 为空）")
	}

	var key []byte
	if len(raw) == 64 {
		if b, err := hex.DecodeString(raw); err == nil {
			key = b
		}
	}
	if key == nil {
		sum := sha256.Sum256([]byte(raw))
		key = sum[:]
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化 AES 失败: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// Encrypt 加密明文，返回 base64(nonce||密文) 字符串。
func (c *Cipher) Encrypt(plain string) (string, error) {
	if c == nil || c.aead == nil {
		return "", fmt.Errorf("加密器未初始化")
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("生成随机数失败: %w", err)
	}
	out := c.aead.Seal(nil, nonce, []byte(plain), nil)
	packed := append(nonce, out...)
	return base64.StdEncoding.EncodeToString(packed), nil
}

// Decrypt 解密 Encrypt 的输出；密文被改动或密钥变更都会失败。
func (c *Cipher) Decrypt(enc string) (string, error) {
	if c == nil || c.aead == nil {
		return "", fmt.Errorf("加密器未初始化")
	}
	packed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc))
	if err != nil {
		return "", fmt.Errorf("密文格式非法: %w", err)
	}
	nonceSize := c.aead.NonceSize()
	if len(packed) <= nonceSize {
		return "", fmt.Errorf("密文长度非法")
	}
	plain, err := c.aead.Open(nil, packed[:nonceSize], packed[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("解密失败（密钥可能已更换）: %w", err)
	}
	return string(plain), nil
}

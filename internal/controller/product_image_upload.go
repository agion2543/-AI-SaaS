package controller

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"strings"

	_ "golang.org/x/image/webp"
)

const (
	productImageMaxDimension = 8192
	productImageMaxPixels    = 16 * 1024 * 1024
)

func validateProductImageUpload(file *multipart.FileHeader, extension string) error {
	source, err := file.Open()
	if err != nil {
		return errors.New("读取商品图片失败")
	}
	defer source.Close()

	config, format, err := image.DecodeConfig(source)
	if err != nil {
		return errors.New("商品文件不是有效的 jpg、png 或 webp 图片")
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > productImageMaxDimension || config.Height > productImageMaxDimension || int64(config.Width)*int64(config.Height) > productImageMaxPixels {
		return errors.New("商品图片尺寸无效或过大")
	}
	if !merchantQRCodeExtensionMatchesFormat(strings.ToLower(extension), format) {
		return errors.New("图片内容与文件扩展名不匹配")
	}
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return errors.New("读取商品图片失败")
	}
	if _, decodedFormat, err := image.Decode(source); err != nil || decodedFormat != format {
		return errors.New("商品文件不是完整有效的图片")
	}
	return nil
}

func randomProductImageFilename(extension string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return "product_" + hex.EncodeToString(random[:]) + strings.ToLower(extension), nil
}

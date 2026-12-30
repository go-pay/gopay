package utils

import "errors"

func unpadPKCS7(data []byte, blockSize int) ([]byte, error) {
	if blockSize <= 0 || blockSize > 255 || len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("AES明文长度或填充块无效")
	}
	var count = int(data[len(data)-1])
	if count == 0 || count > blockSize || count > len(data) {
		return nil, errors.New("AES填充长度无效")
	}
	for _, value := range data[len(data)-count:] {
		if int(value) != count {
			return nil, errors.New("AES填充内容无效")
		}
	}
	return data[:len(data)-count], nil
}

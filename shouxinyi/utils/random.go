package utils

import (
	"crypto/rand"
	"errors"
	"io"
	"math/big"
)

// GenerateRandomString preserves the protocol alphabet while using cryptographic entropy.
func GenerateRandomString(length int) (string, error) {
	return randomStringFrom(rand.Reader, length)
}

func randomStringFrom(source io.Reader, length int) (string, error) {
	if source == nil || length < 0 {
		return "", errors.New("随机字符串参数无效")
	}
	const alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var result = make([]byte, length)
	var limit = big.NewInt(int64(len(alphabet)))
	for index := range result {
		value, err := rand.Int(source, limit)
		if err != nil {
			return "", err
		}
		result[index] = alphabet[value.Int64()]
	}
	return string(result), nil
}

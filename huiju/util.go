package huiju

import (
	"crypto/rand"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/go-pay/gopay"
)

// BodyMap is shared with other GoPay providers.
type BodyMap = gopay.BodyMap

func PruneEmpty(bm BodyMap) BodyMap {
	if bm == nil {
		return bm
	}
	for k := range bm {
		if bm.Get(k) == "" {
			delete(bm, k)
		}
	}
	return bm
}

func KeepOnly(bm BodyMap, keys []string) BodyMap {
	if bm == nil {
		return bm
	}
	allow := make(map[string]struct{}, len(keys))
	for _, k := range keys {
		allow[k] = struct{}{}
	}
	nb := make(BodyMap)
	for k := range bm {
		if _, ok := allow[k]; ok {
			nb[k] = bm[k]
		}
	}
	return nb
}

// 获取随机字符串
//
//	length：字符串长度
func GetRandomString(length int) string {
	return randomString(rand.Reader, length)
}

func randomString(reader io.Reader, length int) string {
	if length <= 0 {
		return ""
	}
	str := "0123456789AaBbCcDdEeFfGgHhIiJjKkLlMmNnOoPpQqRrSsTtUuVvWwXxYyZz"
	result := make([]byte, length)
	upper := big.NewInt(int64(len(str)))
	for i := range result {
		index, err := rand.Int(reader, upper)
		if err != nil {
			return ""
		}
		result[i] = str[index.Int64()]
	}
	return string(result)
}

// 解析时间
func ParseDateTime(timeStr string) (datetime time.Time) {
	datetime, _ = time.ParseInLocation(TimeLayout, timeStr, time.Local)
	return
}

// 格式化Datetime
func FormatDateTime(timeStr string) (formatTime string) {
	//2019-01-04T15:40:00Z
	//2019-01-18 20:51:30+08:00
	if timeStr == "" {
		return ""
	}
	replace := strings.Replace(timeStr, "T", " ", 1)
	if len(replace) < 19 {
		return ""
	}
	formatTime = replace[:19]
	return
}

// 格式化
func FormatDate(dateStr string) (formatDate string) {
	//2020-12-30T00:00:00+08:00
	if dateStr == "" {
		return ""
	}
	split := strings.Split(dateStr, "T")
	formatDate = split[0]
	return
}

// 字符串转Float
func String2Float(floatStr string) (floatNum float64) {
	floatNum, _ = strconv.ParseFloat(floatStr, 64)
	return
}

// Float64转字符串
//
//	floatNum：float64数字
//	prec：精度位数（不传则默认float数字精度）
func Float64ToString(floatNum float64, prec ...int) (floatStr string) {
	if len(prec) > 0 {
		floatStr = strconv.FormatFloat(floatNum, 'f', prec[0], 64)
		return
	}
	floatStr = strconv.FormatFloat(floatNum, 'f', -1, 64)
	return
}

// Float32转字符串
//
//	floatNum：float32数字
//	prec：精度位数（不传则默认float数字精度）
func Float32ToString(floatNum float32, prec ...int) (floatStr string) {
	if len(prec) > 0 {
		floatStr = strconv.FormatFloat(float64(floatNum), 'f', prec[0], 32)
		return
	}
	floatStr = strconv.FormatFloat(float64(floatNum), 'f', -1, 32)
	return
}

// 字符串转Int
func String2Int(intStr string) (intNum int) {
	intNum, _ = strconv.Atoi(intStr)
	return
}

// 字符串转Int64
func String2Int64(intStr string) (int64Num int64) {
	int64Num, _ = strconv.ParseInt(intStr, 10, 64)
	return
}

// Int转字符串
func Int2String(intNum int) (intStr string) {
	intStr = strconv.Itoa(intNum)
	return
}

// Int64转字符串
func Int642String(intNum int64) (int64Str string) {
	//10, 代表10进制
	int64Str = strconv.FormatInt(intNum, 10)
	return
}

// 解密填充模式（去除补全码） PKCS7UnPadding
// 解密时，需要在最后面去掉加密时添加的填充byte
func PKCS7UnPadding(plainText []byte) []byte {
	value, _ := pkcs7Unpad(plainText, 16)
	return value
}

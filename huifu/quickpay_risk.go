package huifu

import (
	"net"
	"regexp"
	"strconv"
	"strings"
)

var (
	quickpayLatitude  = regexp.MustCompile(`^[+-]?[0-9]{1,2}(\.[0-9]{1,6})?$`)
	quickpayLongitude = regexp.MustCompile(`^[+-]?[0-9]{1,3}(\.[0-9]{1,5})?$`)
)

func validQuickpayRisk(x map[string]any) bool {
	ip := quickpayString(x, "ip_addr")
	if _, ok := x["ip_addr"]; ok && (len(ip) > 32 || net.ParseIP(ip) == nil) {
		return false
	}
	if _, ok := x["base_station"]; ok && !tradeID(x["base_station"], 32) {
		return false
	}
	if _, lat := x["latitude"]; lat || x["longitude"] != nil {
		return quickpayCoord(quickpayString(x, "latitude"), quickpayLatitude, 90) &&
			quickpayCoord(quickpayString(x, "longitude"), quickpayLongitude, 180)
	}
	return ip != "" || x["base_station"] != nil
}

func quickpayCoord(text string, pattern *regexp.Regexp, limit int) bool {
	if !pattern.MatchString(text) {
		return false
	}
	whole, frac, _ := strings.Cut(strings.TrimLeft(text, "+-"), ".")
	n, _ := strconv.Atoi(whole)
	return n < limit || n == limit && strings.Trim(frac, "0") == ""
}

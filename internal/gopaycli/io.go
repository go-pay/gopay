package gopaycli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-pay/gopay"
	"github.com/go-pay/gopay/internal/paywire"
)

const (
	requestLimit = 4 << 20
	keyLimit     = 64 << 10
	keyFlags     = " merchant-private-key-file platform-public-key-file"
)

var (
	idPattern     = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
	orderPattern  = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
	amountPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,13})\.[0-9]{2}$`)
	fenPattern    = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)
)

func validID(value string, limit int) bool {
	return len(value) <= limit && idPattern.MatchString(value)
}
func validOrder(value string, limit int) bool {
	return len(value) <= limit && orderPattern.MatchString(value)
}
func validYuan(value string) bool { return amountPattern.MatchString(value) && value != "0.00" }
func sameYuan(got, want string) bool {
	if !validYuan(want) {
		return false
	}
	whole, fraction, _ := strings.Cut(got, ".")
	if len(fraction) > 2 || whole == "" || strings.HasSuffix(got, ".") {
		return false
	}
	return whole+"."+(fraction + "00")[:2] == want
}

func validEvidence(v evidence) bool {
	return (v.Status == "" || validID(v.Status, 32)) && (v.ReturnCode == "" || validID(v.ReturnCode, 32)) && (v.Transaction == "" || validID(v.Transaction, 128))
}

func (r runner) read(path string, limit int) ([]byte, error) {
	if path != "-" {
		return readRegular(path, limit, os.Lstat, os.Open)
	}
	return readBounded(r.in, limit)
}

// Input paths and receipt names use the same identity checks. A receipt's
// lookup and open must both stay relative to its original os.Root.
func readRegular(path string, limit int, lstat func(string) (os.FileInfo, error), open func(string) (*os.File, error)) ([]byte, error) {
	info, err := lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, invalid("invalid input file")
	}
	f, err := open(path)
	if err != nil {
		return nil, invalid("unreadable input file")
	}
	defer f.Close()
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return nil, invalid("input file changed")
	}
	return readBounded(f, limit)
}

func readBounded(in io.Reader, limit int) ([]byte, error) {
	if in == nil {
		return nil, invalid("missing input")
	}
	b, err := io.ReadAll(io.LimitReader(in, int64(limit)+1))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, invalid("invalid input size")
	}
	return b, nil
}

func readKey(file, env string) (string, error) {
	var data []byte
	if file != "" {
		b, err := (runner{}).read(file, keyLimit)
		if err != nil {
			return "", err
		}
		data = b
	} else {
		data = []byte(os.Getenv(env))
	}
	if len(data) == 0 || len(data) > keyLimit {
		return "", invalid("key material is missing or too large")
	}
	if utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
		data = bytes.TrimSpace(data)
	}
	if len(data) == 0 {
		return "", invalid("key material is empty")
	}
	return string(data), nil
}

func (c *call) keys(prefix string) (string, string, error) {
	priv, err := readKey(c.args["merchant-private-key-file"], "GOPAY_"+prefix+"_MERCHANT_PRIVATE_KEY")
	if err != nil {
		return "", "", err
	}
	pub, err := readKey(c.args["platform-public-key-file"], "GOPAY_"+prefix+"_PLATFORM_PUBLIC_KEY")
	if err != nil {
		return "", "", err
	}
	return priv, pub, nil
}

// textFields 限定允许的字段、大小写和字符串类型。不会把任意 JSON 透传给网关。
func (c *call) textFields(allowed string, objects ...string) (map[string]string, error) {
	var data map[string]json.RawMessage
	if paywire.DecodeObject(c.body, paywire.Limit, &data) != nil || len(data) == 0 {
		return nil, invalid("expected one JSON object")
	}
	out := make(map[string]string, len(data))
	for k, raw := range data {
		// 仅显式授权的 JSON 对象字段接受原始对象。保留签名需要的顺序、空格和小数位。
		if slices.Contains(objects, k) && containsOption(allowed, k) && len(raw) > 0 && raw[0] == '{' {
			out[k] = string(raw)
			continue
		}
		var value string
		if k == "" || strings.ContainsAny(k, " \r\t\n") || !strings.Contains(" "+allowed+" ", " "+k+" ") || json.Unmarshal(raw, &value) != nil || value == "" ||
			strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00") {
			return nil, invalid("unexpected, empty or invalid request field")
		}
		out[k] = value
	}
	return out, nil
}

func matches(want, got string) bool { return want == "" || want == got }

func safeLaunchPath(name string) bool {
	if name == "-" {
		return false
	}
	dir, err := os.Stat(filepath.Dir(name))
	if err != nil || !dir.IsDir() {
		return false
	}
	_, err = os.Lstat(name)
	return errors.Is(err, os.ErrNotExist)
}

func httpsURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !strings.ContainsAny(s, "#\\ \t")
}
func date(s string) bool {
	d, err := time.Parse("20060102", s)
	return err == nil && d.Format("20060102") == s
}

// digest 绑定本次请求的完整参数、文件内容、环境与 SDK 版本。不读取密钥。
// 它用于确认参数一致性，不替代商户授权。
func (c *call) digest() string {
	fields := make(map[string]string, len(c.args))
	for k, v := range c.args {
		switch k {
		case "live", "issue", "confirm", "dry-run", "request-file", "timeout":
			continue
		default:
			fields[k] = v
		}
	}
	for key, value := range c.attachments {
		fields[key+"-digest"] = hash(value)
	}
	input, _ := json.Marshal(struct {
		Version string
		Host    string
		Plan    plan
		Fields  map[string]string
		Body    [32]byte
	}{gopay.Version, c.host, c.plan, fields, sha256.Sum256(c.body)})
	return hash(input)
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// 对相同环境、渠道、商户、业务类型及请求号，只允许首次发出。
// 请求摘要包含金额和收款资料，去重标识则刻意排除这些可变字段。
type reference struct{ scope, id string }

func (c *call) reservationName(ref reference) string {
	return hash([]byte(strings.Join([]string{c.Environment, c.Provider, c.merchant, ref.scope, ref.id}, "\x00"))) + ".intent"
}

func (c *call) reservationNames() ([]string, error) {
	if c.Reference == "" || c.scope == "" || c.merchant == "" || c.Provider == "" || c.Environment == "" {
		return nil, invalid("missing reservation identity")
	}
	names := []string{c.reservationName(reference{c.scope, c.Reference})}
	for _, ref := range c.related {
		if ref.id == "" || ref.scope == "" {
			return nil, invalid("missing related order")
		}
		names = append(names, c.reservationName(ref))
	}
	slices.Sort(names)
	if len(slices.Compact(names)) != len(names) {
		return nil, invalid("duplicate related order")
	}
	return names, nil
}

func openStateRoot(dir string) (*os.Root, error) {
	return openStateRootWith(dir, os.Lstat)
}

func openStateRootWith(dir string, lstat func(string) (os.FileInfo, error)) (*os.Root, error) {
	if dir == "" {
		dir = os.Getenv("GOPAY_STATE_DIR")
	}
	if dir == "" {
		path, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(path, "gopay", "operations")
	}
	if !filepath.IsAbs(dir) {
		return nil, errors.New("absolute state directory required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	info, err := lstat(dir)
	if err != nil || !privateStateDirectory(info, runtime.GOOS == "windows") {
		return nil, errors.New("private state directory required")
	}
	return os.OpenRoot(dir)
}

func privateStateDirectory(info os.FileInfo, windows bool) bool {
	return info != nil && info.IsDir() && (windows || info.Mode().Perm()&0077 == 0)
}

func reserve(dir string, c *call) error {
	root, err := openStateRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if check := c.requireReceipt; check != nil {
		name := c.reservationName(check.source)
		if !recordedDigest(root, name, check.plan) || !recordedDigest(root, name+".receipt", check.digest) {
			return errors.New("unconfirmed receipt origin")
		}
	}
	names, err := c.reservationNames()
	if err != nil {
		return err
	}
	if len(names) == 1 && c.afterFace(root, names[0]) {
		names[0] += ".after-face"
	}
	return reserveFiles(root, names, c.digest()+"\n")
}

type reservationRoot interface {
	OpenFile(string, int, os.FileMode) (*os.File, error)
	Lstat(string) (os.FileInfo, error)
	Remove(string) error
	Open(string) (*os.File, error)
}

func reserveFiles(root reservationRoot, names []string, digest string) error {
	type entry struct {
		name string
		info os.FileInfo
	}
	owned := make([]entry, 0, len(names))
	for _, name := range names {
		f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			// 一条明细发生占位冲突时，尚未开始网络请求。只回滚这一次新建、
			// 文件身份仍然相同的占位。不清理其他调用或历史记录。
			if errors.Is(err, os.ErrExist) {
				for _, item := range owned {
					current, e := root.Lstat(item.name)
					if e == nil && os.SameFile(current, item.info) {
						if e := root.Remove(item.name); e != nil {
							return e
						}
					}
				}
			}
			return err
		}
		info, statErr := f.Stat()
		_, writeErr := io.WriteString(f, digest)
		syncErr := f.Sync()
		closeErr := f.Close()
		if err := errors.Join(statErr, writeErr, syncErr, closeErr); err != nil {
			return err
		}
		owned = append(owned, entry{name, info})
	}
	// 文件同步完成才允许发送。进程中断、磁盘异常及网络结果不明都保留现有记录。
	return syncStateRootWith(root, runtime.GOOS == "windows", (*os.File).Sync)
}

func syncStateRootWith(root reservationRoot, windows bool, sync func(*os.File) error) error {
	if windows {
		return nil
	}
	d, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(sync(d), d.Close())
}

// 限制一次命令最多进入一次 RoundTrip，不把敏感信息交给其他地址。
type transport struct {
	mu      sync.Mutex
	base    http.RoundTripper
	dir     string
	call    *call
	blocked string
	sent    bool
}

func newTransport(r runner, c *call) *transport {
	base := r.transport
	if base == nil {
		base = http.DefaultTransport
	}
	return &transport{base: base, dir: r.stateDir, call: c}
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.admit(req); err != nil {
		if req != nil && req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func (t *transport) admit(req *http.Request) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.call
	if req == nil || req.URL == nil || t.sent || t.blocked != "" || c.kind != query && c.kind != submit || c.args["live"] == "" || req.URL.Scheme != "https" || req.URL.Host != c.host || req.URL.User != nil || req.Context().Err() != nil {
		return paywire.ErrEndpoint
	}
	if c.kind == submit {
		if err := reserve(t.dir, c); err != nil {
			t.blocked = "cannot reserve submission, check private state directory"
			if errors.Is(err, os.ErrExist) {
				t.blocked = "request already reserved, query the original reference"
			}
			return paywire.ErrTransport
		}
	}
	if err := req.Context().Err(); err != nil {
		return err
	}
	t.sent = true
	return nil
}

func saveLaunch(path string, values any) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	writeErr := json.NewEncoder(f).Encode(values)
	return errors.Join(writeErr, f.Sync(), f.Close())
}

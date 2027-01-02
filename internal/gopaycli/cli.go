// Package gopaycli 将 GoPay 的支付接口暴露为独立、可脚本调用的命令。
package gopaycli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-pay/gopay"
)

type operation string

const (
	routed   operation = "by-path"
	validate operation = "validate"
	issue    operation = "issue"
	query    operation = "query"
	submit   operation = "submit"
	verify   operation = "verify"
)

type command struct {
	name    string
	kind    operation
	summary string
	flags   string
	prepare func(*call) error
}

type runner struct {
	in        io.Reader
	out       io.Writer
	transport http.RoundTripper
	stateDir  string
}

type call struct {
	recordReceipt  bool
	requireReceipt *receiptCheck
	attachments    map[string][]byte
	command
	args    map[string]string
	timeout time.Duration
	body    []byte
	notice  []byte
	host    string
	related []reference
	plan
	execute   func(context.Context, *http.Client) (evidence, error)
	issueFile func(context.Context, *http.Client) (any, error)
}

// 仅 plan 中的公开字段可进入标准输出。私密参数留在本次调用内。
type plan struct {
	OriginalReference   string    `json:"originalReference,omitempty"`
	OriginalAmount      string    `json:"originalAmount,omitempty"`
	RefundedAmount      string    `json:"refundedAmount,omitempty"`
	Command             string    `json:"command"`
	Provider            string    `json:"provider"`
	Environment         string    `json:"environment"`
	Action              operation `json:"action"`
	MerchantFingerprint string    `json:"merchantFingerprint,omitempty"`
	Reference           string    `json:"reference,omitempty"`
	Amount              string    `json:"amount,omitempty"`
	Unit                string    `json:"unit,omitempty"`
	Product             string    `json:"product,omitempty"`
	AccountType         string    `json:"accountType,omitempty"`
	OrderType           string    `json:"orderType,omitempty"`
	SettlementKind      string    `json:"settlementKind,omitempty"`
	Arrival             string    `json:"intoAcctDateType,omitempty"`
	Currency            string    `json:"currency,omitempty"`
	SnapshotDate        string    `json:"snapshotDate,omitempty"`
	FeeType             string    `json:"feeType,omitempty"`
	ProductTotalFen     string    `json:"productTotalFen,omitempty"`
	ExpectedReceivedFen string    `json:"expectedReceivedFen,omitempty"`
	FeeFen              string    `json:"feeFen,omitempty"`
	BatchSize           int       `json:"batchSize,omitempty"`
	merchant            string
	scope               string
}
type evidence struct {
	FundsAccount     string            `json:"fundsAccount,omitempty"`
	RefundWay        string            `json:"refundWay,omitempty"`
	RefundDiscount   string            `json:"refundDiscountAmount,omitempty"`
	Accounts         []balanceEvidence `json:"accounts,omitempty"`
	Funds            *fundsEvidence    `json:"funds,omitempty"`
	Balance          *balanceEvidence  `json:"balance,omitempty"`
	FaceContinuation bool              `json:"faceContinuation,omitempty"`
	Usable           *bool             `json:"usable,omitempty"`
	ReceiptSaved     bool              `json:"receiptSaved,omitempty"`
	receipt          map[string]string
	Batch            *batchSummary `json:"batch,omitempty"`
	Outcome          string        `json:"outcome"`
	Status           string        `json:"status,omitempty"`
	ReturnCode       string        `json:"returnCode,omitempty"`
	Transaction      string        `json:"transaction,omitempty"`
	Remaining        string        `json:"remaining,omitempty"`
	CreditAmount     string        `json:"creditAmount,omitempty"`
	ChannelStatus    string        `json:"channelStatus,omitempty"`
	AcctStatus       string        `json:"acctStatus,omitempty"`
	MessageType      string        `json:"messageType,omitempty"`
	ReceivedFen      string        `json:"receivedFen,omitempty"`
	Fee              string        `json:"fee,omitempty"`
	RecordCount      *int          `json:"recordCount,omitempty"`
	IsReversed       bool          `json:"isReversed,omitempty"`
	LaunchSaved      bool          `json:"launchSaved,omitempty"`
	launch           map[string]string
}
type result struct {
	plan
	evidence
	Mode         string `json:"mode"`
	Live         bool   `json:"live"`
	Valid        bool   `json:"valid"`
	Sent         bool   `json:"sent"`
	Accepted     bool   `json:"accepted"`
	Unknown      bool   `json:"unknown"`
	Confirmation string `json:"confirmation,omitempty"`
	Error        string `json:"error,omitempty"`
}

type commandError struct {
	code    int
	message string
}

func (e *commandError) Error() string { return e.message }

// ExitCode 区分调用失败、参数错误、渠道终态失败、结果未知和本地提交保护。
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var e *commandError
	if errors.As(err, &e) {
		return e.code
	}
	return 1
}

func invalid(message string) error { return &commandError{2, message} }

func commands() []command {
	return slices.Concat(yeepayCommands(), huijuCommands(), fastpayCommands(), faceCommands(), agreementCommands(), smsCommands(), huifuCommands(), shouxinyiCommands())
}

// Run 向标准输出写一份 JSON。错误不包含输入原文、密钥、上游报文或文件路径。
func Run(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	return (runner{in: in, out: out}).run(ctx, args)
}

func (r runner) run(ctx context.Context, args []string) error {
	if ctx == nil || r.out == nil {
		return invalid("context and output are required")
	}
	if len(args) == 0 {
		return r.help(nil)
	}
	if len(args) == 1 && (args[0] == "version" || args[0] == "--version") {
		return r.write(map[string]string{"version": gopay.Version})
	}
	if args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		return r.help(args[1:])
	}
	if len(args) == 1 {
		return r.help(args)
	}
	if args[len(args)-1] == "--help" || args[len(args)-1] == "-h" {
		return r.help(args[:len(args)-1])
	}
	var c call
	for _, cmd := range commands() {
		if cmd.name == args[0]+" "+args[1] && !strings.ContainsAny(args[0]+args[1], " \r\n\t") {
			c.command = cmd
			c.Provider = args[0]
			c.Command = cmd.name
			c.Environment = "production"
			break
		}
	}
	if c.prepare == nil {
		return r.fail(result{}, invalid("unknown command, see gopay help"))
	}
	if err := c.parse(args[2:]); err != nil {
		return r.fail(result{}, err)
	}
	if ctx.Err() != nil {
		return r.fail(result{}, invalid("cancelled before execution"))
	}
	if err := c.loadProfile(); err != nil {
		return r.fail(result{}, err)
	}
	if path := c.args["request-file"]; path != "" {
		b, err := r.read(path, requestLimit)
		if err != nil {
			return r.fail(result{}, invalid("cannot read bounded request input"))
		}
		c.body = b
	}
	for _, k := range []string{"face-file", "sms-file", "account-file"} {
		if path := c.args[k]; path != "" {
			if path == "-" {
				return r.fail(result{}, invalid("use a private file for saved evidence"))
			}
			value, err := r.read(path, requestLimit)
			if err != nil {
				return r.fail(result{}, invalid("cannot read original receipt file"))
			}
			if c.attachments == nil {
				c.attachments = make(map[string][]byte)
			}
			c.attachments[k] = value
		}
	}
	if containsOption(c.command.flags, "notify-file") {
		path := c.args["notify-file"]
		if path == "" || path == "-" && c.args["request-file"] == "-" {
			return r.fail(result{}, invalid("separate notification and request inputs are required"))
		}
		b, err := r.read(path, requestLimit)
		if err != nil {
			return r.fail(result{}, invalid("cannot read notification input"))
		}
		c.notice = b
	}
	if err := c.prepare(&c); err != nil {
		return r.fail(result{}, err)
	}
	c.Action = c.kind
	c.MerchantFingerprint = hash([]byte(c.Provider + "\x00" + c.merchant))[:12]
	if c.kind != submit && c.kind != issue && (c.args["confirm"] != "" || c.args["launch-file"] != "") {
		return r.fail(result{}, invalid("unexpected submission flags"))
	}
	if path := c.args["receipt-file"]; path != "" && !safeLaunchPath(path) {
		return r.fail(result{}, invalid("use a new receipt file in an existing private directory"))
	}
	if path := c.args["launch-file"]; path != "" {
		if !safeLaunchPath(path) {
			return r.fail(result{}, invalid("use a new launch file in an existing private directory"))
		}
	}
	return r.perform(ctx, &c)
}

func (cmd command) options() []string {
	flags := append(strings.Fields(cmd.flags), "profile")
	if cmd.kind == issue {
		return append(flags, "issue", "dry-run", "confirm")
	}
	if cmd.kind == validate || cmd.kind == verify {
		return flags
	}
	flags = append(flags, "live", "dry-run", "timeout")
	if cmd.kind == submit {
		flags = append(flags, "confirm")
	}
	return flags
}

func (c *call) parse(args []string) error {
	fs := flag.NewFlagSet(c.name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	c.args = make(map[string]string)
	for _, name := range c.options() {
		set := func(value string) error {
			if _, used := c.args[name]; used || value == "" || strings.HasPrefix(value, "--") || strings.TrimSpace(value) != value || strings.ContainsAny(value, "\r\n\x00") {
				return invalid("invalid or duplicate flag")
			}
			c.args[name] = value
			return nil
		}
		if name == "live" || name == "dry-run" || name == "issue" {
			fs.BoolFunc(name, "", func(v string) error {
				if v != "true" {
					return invalid("invalid switch")
				}
				return set(v)
			})
		} else {
			fs.Func(name, "", set)
		}
	}
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return invalid("invalid, duplicate or unexpected argument, see command --help")
	}
	if (c.args["live"] != "" || c.args["issue"] != "") && c.args["dry-run"] != "" || c.args["confirm"] != "" && c.args["live"] == "" && c.args["issue"] == "" {
		return invalid("incompatible execution flags")
	}
	c.timeout = 30 * time.Second
	if raw := c.args["timeout"]; raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < time.Second || d > 5*time.Minute {
			return invalid("timeout must be 1s to 5m")
		}
		c.timeout = d
	}
	return nil
}

func containsOption(options, flag string) bool { return slices.Contains(strings.Fields(options), flag) }

func (r runner) help(args []string) error {
	if len(args) == 1 && args[0] == "--all" {
		return r.catalog("")
	}
	if len(args) == 2 && args[1] == "--all" {
		return r.catalog(args[0])
	}
	var list []string
	if len(args) == 0 {
		list = append(list, "version", "help")
	}
	for _, cmd := range commands() {
		switch len(args) {
		case 0:
			list = append(list, cmd.name)
		case 1:
			if strings.HasPrefix(cmd.name, args[0]+" ") {
				list = append(list, cmd.name)
			}
		case 2:
			if strings.Join(args, " ") == cmd.name {
				return r.write(cmd.help())
			}
		}
	}
	if len(list) == 0 {
		return r.fail(result{}, invalid("unknown command, see gopay help"))
	}
	return r.write(struct {
		Name     string   `json:"name"`
		Commands []string `json:"commands"`
		Safety   string   `json:"safety"`
	}{"gopay", list, "默认离线校验。查询加 --live，提交另需 --confirm 和本次计划摘要。网银和支付宝 H5 直接跳转表单用 --issue --confirm 本地签发。help --all 显示参数与示例。"})
}

func (r runner) write(value any) error {
	enc := json.NewEncoder(r.out)
	if err := enc.Encode(value); err != nil {
		return &commandError{1, "cannot write command result"}
	}
	return nil
}

func (r runner) fail(res result, err error) error {
	var e *commandError
	if !errors.As(err, &e) {
		e = &commandError{2, "invalid provider parameters"}
	}
	if res.Outcome == "" {
		res.Outcome = "not_sent"
	}
	res.Error = e.message
	if err := r.write(res); err != nil {
		return err
	}
	return e
}

func (r runner) perform(ctx context.Context, c *call) error {
	res := result{plan: c.plan, Mode: "dry-run", Valid: true}
	res.Outcome = "validated"
	if c.kind == issue {
		return r.issueMaterial(ctx, c, res)
	}
	if c.kind == submit {
		if c.scope == "" || c.Reference == "" || c.merchant == "" {
			return r.fail(result{}, invalid("missing submission identity"))
		}
		if c.args["live"] == "" {
			res.Confirmation = c.digest()
		} else if c.args["confirm"] != c.digest() {
			res.Outcome = "blocked"
			return r.fail(res, invalid("use --live --confirm with the exact dry-run digest"))
		}
	}
	if c.kind == validate || (c.kind != verify && c.args["live"] == "") {
		return r.write(res)
	}
	if c.execute == nil || c.kind == routed {
		return r.fail(result{}, invalid("unsupported command"))
	}
	if c.kind == verify {
		res.Mode = "verify"
	} else {
		res.Mode = "live"
		res.Live = true
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	tx := newTransport(r, c)
	ev, err := c.execute(ctx, &http.Client{Transport: tx, Timeout: c.timeout})
	res.Sent = tx.sent
	if tx.blocked != "" {
		res.Outcome = "blocked"
		return r.fail(res, &commandError{5, tx.blocked})
	}
	if err != nil {
		if res.Sent {
			res.Outcome = "unknown"
			res.Unknown = true
			return r.fail(res, &commandError{4, "result unconfirmed, query the original reference before any further action"})
		}
		if c.kind == verify {
			res.Outcome = "unverified"
			return r.fail(res, &commandError{4, "callback could not be verified against the original request"})
		}
		res.Outcome = "not_sent"
		return r.fail(res, invalid("client configuration or request rejected before dispatch"))
	}
	if !validEvidence(ev) || c.kind != verify && !res.Sent {
		res.Outcome = "unknown"
		res.Unknown = true
		return r.fail(res, &commandError{4, "incomplete provider evidence"})
	}
	res.evidence = ev
	switch ev.Outcome {
	case "accepted":
		res.Accepted = true
	case "succeeded", "pending", "closed", "observed":
	case "verification_required":
		if ev.FaceContinuation {
			if err := markSMSChallenge(r.stateDir, c); err != nil {
				res.FaceContinuation = false
				return r.fail(res, &commandError{5, "cannot record verification challenge, check the original order"})
			}
		}
		return r.fail(res, &commandError{3, "provider requires identity verification, no automatic retry"})
	case "suspended":
		return r.fail(res, &commandError{3, "refund suspended, review the original refund without resubmitting"})
	case "accounting_exception":
		return r.fail(res, &commandError{3, "recharge credit requires review, query the original request without resubmitting"})
	case "partial":
		return r.fail(res, &commandError{3, "batch partially completed, check individual results without resubmitting"})
	case "failed", "cancelled", "reversed", "rejected":
		return r.fail(res, &commandError{3, "provider reports a negative result"})
	default:
		res.Outcome = "unknown"
		res.Unknown = true
		return r.fail(res, &commandError{4, "unexpected provider result"})
	}
	if file := c.args["receipt-file"]; file != "" && len(ev.receipt) > 0 {
		if c.recordReceipt && recordReceipt(r.stateDir, c, ev.receipt) != nil {
			return r.fail(res, &commandError{5, "cannot record receipt after submission, query the original request"})
		}
		if saveLaunch(file, ev.receipt) != nil {
			return r.fail(res, &commandError{1, "cannot save private receipt, do not repeat the submission"})
		}
		res.ReceiptSaved = true
	}
	if file := c.args["launch-file"]; file != "" {
		if len(ev.launch) == 0 || saveLaunch(file, ev.launch) != nil {
			return r.fail(res, &commandError{1, "launch data unavailable, do not repeat the submission"})
		}
		res.LaunchSaved = true
	}
	return r.write(res)
}

// issueMaterial 只生成需要授权的本地签名材料。禁止发出 HTTP 请求，
// 在写出文件前按原订单登记，避免并发签出多份可提交材料。
func (r runner) issueMaterial(ctx context.Context, c *call, res result) error {
	if c.issueFile == nil || c.args["launch-file"] == "" || c.Reference == "" || c.scope == "" || c.merchant == "" {
		return r.fail(result{}, invalid("invalid signing request"))
	}
	digest := c.digest()
	if c.args["issue"] == "" {
		res.Confirmation = digest
		return r.write(res)
	}
	if c.args["confirm"] != digest {
		res.Outcome = "blocked"
		return r.fail(res, invalid("use --issue --confirm with the exact dry-run digest"))
	}
	res.Mode = "issue"
	res.Outcome = "not_sent"
	data, err := c.issueFile(ctx, &http.Client{Transport: newTransport(r, c), Timeout: c.timeout})
	if err != nil || data == nil || ctx.Err() != nil {
		return r.fail(res, invalid("cannot sign private material"))
	}
	if err := reserve(r.stateDir, c); err != nil {
		res.Outcome = "blocked"
		return r.fail(res, &commandError{5, "cannot reserve signed order, check the original reference"})
	}
	if ctx.Err() != nil || saveLaunch(c.args["launch-file"], data) != nil {
		return r.fail(res, &commandError{1, "cannot save private material, check the original reference"})
	}
	res.Outcome = "issued"
	res.LaunchSaved = true
	return r.write(res)
}

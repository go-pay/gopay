// Command gopay 通过 GoPay 发起单次支付操作、查询原单或验证渠道通知。
package main

import (
	"context"
	"io"
	"os"
	"os/signal"

	"github.com/go-pay/gopay/internal/gopaycli"
)

var exitProcess = os.Exit

func main() {
	exitProcess(run(os.Args[1:], os.Stdin, os.Stdout))
}

func run(args []string, in io.Reader, out io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return gopaycli.ExitCode(gopaycli.Run(ctx, args, in, out))
}

// Command aes-rotate re-encrypts stored AES ciphertexts from the current
// AES_SECRET to a new one entered interactively (never via flags, env, or
// chat). Default is a read-only dry-run; -execute performs the rotation in
// one transaction. After a successful execute, update AES_SECRET in the
// server environment to the new value and restart the service immediately;
// until then the running service still holds the old key.
package main

import (
	"bufio"
	"crypto/subtle"
	"flag"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"go-web-gin-health/internal/adminrecovery"
	"go-web-gin-health/internal/bootstrap"
	"go-web-gin-health/internal/config"
	"go-web-gin-health/internal/service"
)

func main() {
	execute := flag.Bool("execute", false, "实际执行重加密；缺省只预览校验不写库")
	allowProduction := flag.Bool("allow-production", false, "在生产机本地轮换时显式确认；仍仅允许本机数据库目标")
	flag.Parse()
	if err := run(*execute, *allowProduction); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}

func readSecret(prompt string) ([]byte, error) {
	fmt.Fprint(os.Stderr, prompt)
	secret, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return nil, fmt.Errorf("无法安全读取新密钥；请在交互式终端运行: %w", err)
	}
	return secret, nil
}

func run(execute, allowProduction bool) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("加载本地配置失败: %w", err)
	}
	if err := adminrecovery.ValidateLocalTarget(cfg.AppEnv, cfg.MySQLDSN, allowProduction); err != nil {
		return err
	}
	newSecret, err := readSecret("新 AES 密钥（恰好32字节，输入不可见）: ")
	if err != nil {
		return err
	}
	defer clear(newSecret)
	confirmation, err := readSecret("再次输入新 AES 密钥: ")
	if err != nil {
		return err
	}
	defer clear(confirmation)
	if subtle.ConstantTimeCompare(newSecret, confirmation) != 1 {
		return fmt.Errorf("两次输入不一致，未修改任何数据")
	}

	db, err := gorm.Open(mysql.Open(cfg.MySQLDSN), bootstrap.SafeGORMConfig())
	if err != nil {
		return fmt.Errorf("打开本地数据库失败: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("打开本地数据库连接失败")
	}
	defer sqlDB.Close()
	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("无法连接本地数据库: %w", err)
	}

	rotation := service.NewAESRotationService(db)
	plan, err := rotation.DryRun(cfg.AESSecret, string(newSecret))
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "预览：系统配置密文 %d 条，支付渠道密钥字段 %d 个，全部可用当前密钥解密。\n",
		plan.SystemConfigs, plan.PaymentChannelFields)
	if !execute {
		fmt.Fprintln(os.Stdout, "未执行（dry-run）。确认备份后加 -execute 实际轮换。")
		return nil
	}
	fmt.Fprint(os.Stderr, "输入“确认轮换”执行重加密: ")
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "确认轮换" {
		return fmt.Errorf("未确认，未修改任何数据")
	}
	done, err := rotation.Execute(cfg.AESSecret, string(newSecret), plan)
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stdout, "轮换完成：共重加密 %d 条密文。请立即把服务器环境 AES_SECRET 更新为新值并重启服务。\n", done.Total())
	return nil
}

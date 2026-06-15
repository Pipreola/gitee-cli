// Package cmd: 命令族共享的小工具函数。
package cmd

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"gitee-cli/pkg/config"
)

// loadAuthAndRepo 加载配置、校验认证并解析当前 git 仓库，是大多数命令的公共前置步骤。
//
// 它统一封装了三个高频步骤：
//  1. 加载本地配置（失败即报错）；
//  2. 校验 token 非空（未登录时返回带操作建议的错误）；
//  3. 从 git remote 推断当前 owner/repo。
func loadAuthAndRepo(loadConfig func() (*config.Config, error), git gitRunner) (*config.Config, string, string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, "", "", fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return nil, "", "", fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	owner, repo, err := getCurrentRepo(git)
	if err != nil {
		return nil, "", "", fmt.Errorf("获取仓库信息失败: %w", err)
	}
	return cfg, owner, repo, nil
}

// readYesNo 从 r 读取一行并判定是否为肯定回答（y/yes，大小写不敏感）。
// 空行或其他输入均视为否定，符合 "(y/N)" 的默认拒绝语义。
func readYesNo(r io.Reader) (bool, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return false, err
		}
		return false, nil
	}
	answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
	return answer == "y" || answer == "yes", nil
}

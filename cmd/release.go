package cmd

import "github.com/spf13/cobra"

// newReleaseCmd 创建 release 父命令。
func newReleaseCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "release <command>",
		Short: "管理仓库发行版",
		Long: `管理 Gitee 仓库的发行版（Release），包括列表查看、详情查看、创建与删除。

发行版基于 Git tag 发布，可附带标题、说明（Markdown）与附件。`,
	}

	cmd.AddCommand(newReleaseListCmd())
	cmd.AddCommand(newReleaseViewCmd())
	cmd.AddCommand(newReleaseCreateCmd())
	cmd.AddCommand(newReleaseDeleteCmd())

	return cmd
}

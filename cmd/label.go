// Package cmd: gitee label 命令族 —— 仓库标签管理。
package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// labelEnv 聚合 label 命令族的外部依赖，使核心流程可在测试中完全注入。
type labelEnv struct {
	git         gitRunner
	loadConfig  func() (*config.Config, error)
	listLabels  func(ctx context.Context, host, token, owner, repo string) ([]api.Label, error)
	createLabel func(ctx context.Context, host, token, owner, repo string, input *api.CreateLabelInput) (*api.Label, error)
	deleteLabel func(ctx context.Context, host, token, owner, repo, name string) error
	out         io.Writer
	in          io.Reader
	isTTY       func() bool
}

// defaultLabelEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultLabelEnv() labelEnv {
	return labelEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		listLabels: func(ctx context.Context, host, token, owner, repo string) ([]api.Label, error) {
			return api.NewClient(host, token).ListLabels(ctx, owner, repo)
		},
		createLabel: func(ctx context.Context, host, token, owner, repo string, input *api.CreateLabelInput) (*api.Label, error) {
			return api.NewClient(host, token).CreateLabel(ctx, owner, repo, input)
		},
		deleteLabel: func(ctx context.Context, host, token, owner, repo, name string) error {
			return api.NewClient(host, token).DeleteLabel(ctx, owner, repo, name)
		},
		out:   os.Stdout,
		in:    os.Stdin,
		isTTY: stdoutIsTTY,
	}
}

// newLabelCmd 创建 label 父命令。
func newLabelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "label <command>",
		Short: "管理仓库标签",
		Long:  "管理 Gitee 仓库的标签（Label），支持列出、创建、删除。",
	}
	cmd.AddCommand(newLabelListCmd())
	cmd.AddCommand(newLabelCreateCmd())
	cmd.AddCommand(newLabelDeleteCmd())
	return cmd
}

// labelListOptions 收集 label list 子命令的全部参数。
type labelListOptions struct {
	jsonOut bool
	noColor bool
}

// newLabelListCmd 创建 label list 子命令。
func newLabelListCmd() *cobra.Command {
	opts := labelListOptions{}

	cmd := &cobra.Command{
		Use:   "list",
		Short: "列出仓库标签",
		Long: `列出当前仓库的全部标签。

Gitee v5 标签接口不分页，一次返回全部标签。使用 --json 输出原始 JSON。`,
		Example: `  # 列出当前仓库的标签
  gitee label list

  # 输出 JSON 格式
  gitee label list --json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runLabelList(context.Background(), opts, defaultLabelEnv())
		},
	}

	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")
	cmd.Flags().BoolVar(&opts.noColor, "no-color", false, "禁用颜色输出")
	return cmd
}

// runLabelList 执行 label list 的核心流程。
func runLabelList(ctx context.Context, opts labelListOptions, env labelEnv) error {
	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	labels, err := env.listLabels(ctx, cfg.Host, cfg.Token, owner, repo)
	if err != nil {
		return fmt.Errorf("查询标签列表失败: %w", err)
	}

	if opts.jsonOut {
		enc := json.NewEncoder(env.out)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		return enc.Encode(labels)
	}

	useColor := !opts.noColor && env.isTTY()
	return writeLabelListTable(env.out, labels, owner, repo, useColor)
}

// writeLabelListTable 以表格形式输出标签列表。
func writeLabelListTable(w io.Writer, labels []api.Label, owner, repo string, useColor bool) error {
	if len(labels) == 0 {
		_, err := fmt.Fprintf(w, "%s/%s 中没有标签。\n", owner, repo)
		return err
	}

	fmt.Fprintf(w, "Showing %d %s in %s/%s\n\n", len(labels), pluralize(len(labels), "label", "labels"), owner, repo)

	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tCOLOR\tID")
	for _, l := range labels {
		color := l.Color
		if color == "" {
			color = "-"
		} else {
			color = "#" + color
		}
		fmt.Fprintf(tw, "%s\t%s\t%d\n", colorize(l.Name, colorCyan, useColor), color, l.ID)
	}
	return tw.Flush()
}

// labelCreateOptions 收集 label create 子命令的全部参数。
type labelCreateOptions struct {
	// name 是标签名称（必填，也可通过位置参数传入）。
	name string
	// color 是标签颜色（必填，十六进制）。
	color string
	// jsonOut 标记是否以 JSON 输出结果。
	jsonOut bool
}

// newLabelCreateCmd 创建 label create 子命令。
func newLabelCreateCmd() *cobra.Command {
	opts := labelCreateOptions{}

	cmd := &cobra.Command{
		Use:   "create [name]",
		Short: "创建仓库标签",
		Long: `在当前仓库中创建一个标签。

标签名称可通过位置参数或 --name 指定。
颜色为必填，使用十六进制（带或不带 # 前缀均可）。`,
		Example: `  # 创建 bug 标签（红色）
  gitee label create bug --color "#ee0701"

  # 通过 --name 指定（等价）
  gitee label create --name bug --color ee0701`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.name = args[0]
			}
			return runLabelCreate(context.Background(), opts, defaultLabelEnv())
		},
	}

	cmd.Flags().StringVarP(&opts.name, "name", "n", "", "标签名称（必填，也可通过位置参数传入）")
	cmd.Flags().StringVarP(&opts.color, "color", "c", "", "标签颜色，十六进制（必填，例如 #ededed 或 ededed）")
	cmd.Flags().BoolVar(&opts.jsonOut, "json", false, "输出 JSON 格式")

	return cmd
}

// runLabelCreate 执行 label create 的核心流程。
func runLabelCreate(ctx context.Context, opts labelCreateOptions, env labelEnv) error {
	if opts.name == "" {
		return fmt.Errorf("标签名称不能为空，请通过位置参数或 --name 指定")
	}
	if opts.color == "" {
		return fmt.Errorf("--color 是必填参数（例如 #ededed 或 ededed）")
	}

	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	label, err := env.createLabel(ctx, cfg.Host, cfg.Token, owner, repo, &api.CreateLabelInput{
		Name:  opts.name,
		Color: opts.color,
	})
	if err != nil {
		return fmt.Errorf("创建标签失败: %w", err)
	}

	if opts.jsonOut {
		return writeJSONValue(env.out, label)
	}

	fmt.Fprintf(env.out, "✅ 标签创建成功！\n")
	fmt.Fprintf(env.out, "   名称: %s\n", label.Name)
	if label.Color != "" {
		fmt.Fprintf(env.out, "   颜色: #%s\n", label.Color)
	}
	fmt.Fprintf(env.out, "   ID:   %d\n", label.ID)
	return nil
}

// labelDeleteOptions 收集 label delete 子命令的全部参数。
type labelDeleteOptions struct {
	// name 是要删除的标签名称（必填）。
	name string
	// confirm 在传入 --yes 时跳过交互确认。
	confirm bool
}

// newLabelDeleteCmd 创建 label delete 子命令。
func newLabelDeleteCmd() *cobra.Command {
	opts := labelDeleteOptions{}

	cmd := &cobra.Command{
		Use:   "delete <name>",
		Short: "删除仓库标签",
		Long: `按名称删除当前仓库的标签。

默认会要求交互确认；传入 --yes 可跳过确认（适合脚本场景）。`,
		Example: `  # 删除标签 bug（交互确认）
  gitee label delete bug

  # 跳过确认
  gitee label delete bug --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.name = strings.TrimSpace(args[0])
			return runLabelDelete(context.Background(), opts, defaultLabelEnv())
		},
	}

	cmd.Flags().BoolVarP(&opts.confirm, "yes", "y", false, "跳过交互确认")
	return cmd
}

// runLabelDelete 执行 label delete 的核心流程。
func runLabelDelete(ctx context.Context, opts labelDeleteOptions, env labelEnv) error {
	if opts.name == "" {
		return fmt.Errorf("标签名称不能为空")
	}

	cfg, owner, repo, err := loadAuthAndRepo(env.loadConfig, env.git)
	if err != nil {
		return err
	}

	if !opts.confirm {
		if !env.isTTY() {
			return fmt.Errorf("非交互环境下删除标签需要传入 --yes 确认")
		}
		fmt.Fprintf(env.out, "确认删除 %s/%s 中的标签 %q ? (y/N) ", owner, repo, opts.name)
		ok, err := readYesNo(env.in)
		if err != nil {
			return fmt.Errorf("读取确认输入失败: %w", err)
		}
		if !ok {
			fmt.Fprintln(env.out, "已取消。")
			return nil
		}
	}

	if err := env.deleteLabel(ctx, cfg.Host, cfg.Token, owner, repo, opts.name); err != nil {
		return fmt.Errorf("删除标签失败: %w", err)
	}
	fmt.Fprintf(env.out, "✅ 标签 %q 已删除\n", opts.name)
	return nil
}

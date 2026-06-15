package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"gitee-cli/pkg/api"
	"gitee-cli/pkg/config"
)

// releaseCreateOptions 收集 release create 子命令的全部参数。
type releaseCreateOptions struct {
	tag        string
	target     string
	title      string
	notes      string
	notesFile  string
	prerelease bool
}

// releaseCreateEnv 聚合 release create 的外部依赖，使核心流程可在测试中完全注入。
type releaseCreateEnv struct {
	git           gitRunner
	loadConfig    func() (*config.Config, error)
	createRelease func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error)
	readFile      func(path string) ([]byte, error)
	in            io.Reader
	out           io.Writer
}

// defaultReleaseCreateEnv 返回基于真实 git / 配置 / API 的依赖集合。
func defaultReleaseCreateEnv() releaseCreateEnv {
	return releaseCreateEnv{
		git:        execGitRunner{},
		loadConfig: config.Load,
		createRelease: func(ctx context.Context, host, token, owner, repo string, input *api.CreateReleaseInput) (*api.Release, error) {
			client := api.NewClient(host, token)
			return client.CreateRelease(ctx, owner, repo, input)
		},
		readFile: os.ReadFile,
		in:       os.Stdin,
		out:      os.Stdout,
	}
}

// newReleaseCreateCmd 创建 release create 子命令。
func newReleaseCreateCmd() *cobra.Command {
	opts := releaseCreateOptions{}

	cmd := &cobra.Command{
		Use:   "create [tag]",
		Short: "创建发行版",
		Long: `创建一个新的发行版。

发行版基于 Git tag 发布。如果 tag 已存在，--target 字段会被服务端忽略；
若 tag 不存在，需要通过 --target 指定要创建 tag 的目标分支或 commit SHA。

注意：Gitee v5 当前接口不支持随发行版直接上传附件，附件需要在发行版页面单独上传。`,
		Example: `  # 创建一个正式发行版
  gitee release create v1.0.0 --target master --title "v1.0.0" --notes "首次发布"

  # 从文件读取发行说明
  gitee release create v1.0.0 --target master --title "v1.0.0" --notes-file CHANGELOG.md

  # 创建预发布版本
  gitee release create v1.0.0-rc1 --target develop --title "1.0 RC1" --notes "..." --prerelease

  # 不带参数进入交互式模式
  gitee release create`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.tag = args[0]
			}
			return runReleaseCreate(context.Background(), opts, defaultReleaseCreateEnv())
		},
	}

	cmd.Flags().StringVar(&opts.tag, "tag", "", "tag 名称（位置参数）")
	cmd.Flags().StringVar(&opts.target, "target", "", "tag 创建时关联的分支或 commit（必填，tag 已存在时会被忽略）")
	cmd.Flags().StringVarP(&opts.title, "title", "t", "", "发行版标题（默认使用 tag 名称）")
	cmd.Flags().StringVarP(&opts.notes, "notes", "n", "", "发行版说明（Markdown）")
	cmd.Flags().StringVarP(&opts.notesFile, "notes-file", "F", "", "从文件读取发行版说明")
	cmd.Flags().BoolVarP(&opts.prerelease, "prerelease", "p", false, "标记为预发布版本")

	cmd.MarkFlagsMutuallyExclusive("notes", "notes-file")

	return cmd
}

// runReleaseCreate 执行 release create 的核心流程。
func runReleaseCreate(ctx context.Context, opts releaseCreateOptions, env releaseCreateEnv) error {
	// 1. 加载配置，检查认证
	cfg, err := env.loadConfig()
	if err != nil {
		return fmt.Errorf("加载配置失败: %w", err)
	}
	if cfg.Token == "" {
		return fmt.Errorf("未登录，请先运行 'gitee auth login' 进行认证")
	}

	// 2. 解析当前仓库
	owner, repo, err := getCurrentRepo(env.git)
	if err != nil {
		return fmt.Errorf("获取仓库信息失败: %w", err)
	}

	// 3. 解析说明内容：--notes-file 优先于 --notes
	notes := opts.notes
	if opts.notesFile != "" {
		content, err := env.readFile(opts.notesFile)
		if err != nil {
			return fmt.Errorf("读取文件 %q 失败: %w", opts.notesFile, err)
		}
		notes = string(content)
	}

	// 4. 交互式补齐缺失字段
	scanner := bufio.NewScanner(env.in)
	tag := strings.TrimSpace(opts.tag)
	if tag == "" {
		fmt.Fprint(env.out, "请输入 tag 名称（如 v1.0.0）: ")
		if scanner.Scan() {
			tag = strings.TrimSpace(scanner.Text())
		}
		if tag == "" {
			return fmt.Errorf("tag 名称不能为空")
		}
	}

	target := strings.TrimSpace(opts.target)
	if target == "" {
		fmt.Fprint(env.out, "请输入 target_commitish（分支名或 commit SHA，例如 master）: ")
		if scanner.Scan() {
			target = strings.TrimSpace(scanner.Text())
		}
		if target == "" {
			return fmt.Errorf("target 不能为空")
		}
	}

	title := strings.TrimSpace(opts.title)
	if title == "" {
		// 默认使用 tag 名称作为标题，避免再次询问
		title = tag
	}

	if strings.TrimSpace(notes) == "" {
		fmt.Fprint(env.out, "请输入发行版说明（可选，按回车跳过将使用占位文案）: ")
		if scanner.Scan() {
			notes = strings.TrimSpace(scanner.Text())
		}
		if strings.TrimSpace(notes) == "" {
			// Gitee v5 要求 body 非空，缺省时使用 tag 名作为占位说明
			notes = tag
		}
	}

	// 5. 构造请求体
	input := &api.CreateReleaseInput{
		TagName:         tag,
		Name:            title,
		Body:            notes,
		TargetCommitish: target,
		Prerelease:      opts.prerelease,
	}

	// 6. 调用 API
	rel, err := env.createRelease(ctx, cfg.Host, cfg.Token, owner, repo, input)
	if err != nil {
		return fmt.Errorf("创建发行版失败: %w", err)
	}

	// 7. 输出成功信息
	fmt.Fprintf(env.out, "\n✅ 发行版创建成功！\n")
	fmt.Fprintf(env.out, "   ID: %d\n", rel.ID)
	fmt.Fprintf(env.out, "   Tag: %s\n", rel.TagName)
	fmt.Fprintf(env.out, "   标题: %s\n", rel.Name)
	if rel.TargetCommitish != "" {
		fmt.Fprintf(env.out, "   目标: %s\n", rel.TargetCommitish)
	}
	if rel.Prerelease {
		fmt.Fprintf(env.out, "   类型: 预发布\n")
	}
	return nil
}

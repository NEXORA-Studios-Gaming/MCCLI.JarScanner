package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"fileinjar/jarscan"
	"github.com/charmbracelet/lipgloss"
	"github.com/urfave/cli/v2"
)

const (
	defaultFilesRoot     = "mods"
	defaultTargetPattern = "assets/sodium/shaders/blocks/block_layer_opaque.vsh"
	defaultMaxDepth      = 50
)

var version = "dev"

func main() {
	app := &cli.App{
		Name:    "jarscan",
		Version: version,
		Usage:   "在 zip/jar（包括嵌套归档）中查找文件",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "files-root",
				Aliases: []string{"r"},
				Value:   defaultFilesRoot,
				Usage:   "需要被扫描的文件所在的文件夹",
			},
			&cli.StringFlag{
				Name:    "target-pattern",
				Aliases: []string{"p"},
				Value:   defaultTargetPattern,
				Usage:   "需要被扫描的文件名规则",
			},
			&cli.IntFlag{
				Name:    "match-mode",
				Aliases: []string{"m"},
				Value:   0,
				Usage:   "匹配模式：0 精确匹配，1 匹配最终文件名，2 匹配路径链任一段",
			},
			&cli.IntFlag{
				Name:    "max-depth",
				Aliases: []string{"d"},
				Value:   defaultMaxDepth,
				Usage:   "最大扫描深度（归档嵌套和路径段累计）",
			},
		},
		Action: func(ctx *cli.Context) error {
			root := ctx.String("files-root")
			pattern := ctx.String("target-pattern")
			mode := ctx.Int("match-mode")
			maxDepth := ctx.Int("max-depth")
			positional := ctx.Args().Slice()
			flagsUsed := ctx.IsSet("files-root") || ctx.IsSet("target-pattern") || ctx.IsSet("match-mode") || ctx.IsSet("max-depth")

			if flagsUsed {
				if len(positional) != 0 {
					return cli.Exit("不能在传递 flag 时再追加位置参数", 2)
				}
			} else {
				if len(positional) > 3 {
					return cli.Exit("用法: jarscan [文件夹 [规则 [匹配模式]]]", 2)
				}
				if len(positional) >= 1 {
					root = positional[0]
				}
				if len(positional) >= 2 {
					pattern = positional[1]
				}
				if len(positional) == 3 {
					parsed, err := strconv.Atoi(positional[2])
					if err != nil {
						return cli.Exit("匹配模式只能是 0、1 或 2", 2)
					}
					mode = parsed
				}
			}

			if mode < 0 || mode > 2 {
				return cli.Exit("匹配模式只能是 0、1 或 2", 2)
			}
			if maxDepth < 1 {
				return cli.Exit("最大扫描深度必须至少为 1", 2)
			}
			archiveCount, results, err := jarscan.Scan(root, pattern, jarscan.MatchMode(mode), maxDepth, os.Stderr)
			if err != nil {
				return err
			}
			fmt.Println(renderSummary(archiveCount, pattern, mode))
			printResults(results, pattern)
			return nil
		},
	}

	if err := app.Run(os.Args); err != nil {
		if exitErr, ok := err.(cli.ExitCoder); ok {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exitErr.ExitCode())
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func renderSummary(archiveCount int, pattern string, mode int) string {
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99")).Render("JAR 文件扫描")
	metadata := []string{
		fmt.Sprintf("扫描归档：%d 个 zip/jar", archiveCount),
		fmt.Sprintf("匹配规则：%s", pattern),
		fmt.Sprintf("匹配模式：%d", mode),
	}
	content := strings.Join(append([]string{title}, metadata...), "\n")
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(0, 1).Render(content)
}

func printResults(results [][]string, pattern string) {
	if len(results) == 0 {
		message := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")).Render("未找到匹配 " + fmt.Sprintf("%q", pattern) + " 的文件")
		fmt.Println("\n" + message)
		return
	}
	count := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42")).Render(fmt.Sprintf("找到 %d 处匹配:", len(results)))
	fmt.Println("\n" + count)
	for _, chain := range results {
		if len(chain) == 1 {
			tag := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42")).Render("[直接]")
			fmt.Printf("  %s %s\n", tag, chain[0])
		} else {
			tag := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("[嵌套]")
			fmt.Printf("  %s %s\n", tag, strings.Join(chain, " -> "))
		}
	}

	tops := make(map[string]struct{})
	for _, chain := range results {
		tops[chain[0]] = struct{}{}
	}
	sortedTops := make([]string, 0, len(tops))
	for top := range tops {
		sortedTops = append(sortedTops, top)
	}
	sort.Strings(sortedTops)
	topHeader := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("99")).Render("涉及的顶层模组 (逐项去重):")
	fmt.Println("\n" + topHeader)
	for _, top := range sortedTops {
		fmt.Printf("  - %s\n", top)
	}
}

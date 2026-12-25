package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/dawgnation1986/toolbox/internal/ops"
)

const (
	ansiReset   = "\033[0m"
	ansiBold    = "\033[1m"
	ansiDim     = "\033[2m"
	ansiUnder   = "\033[4m"
	ansiRed     = "\033[38;5;203m"
	ansiGreen   = "\033[38;5;114m"
	ansiYellow  = "\033[38;5;221m"
	ansiBlue    = "\033[38;5;75m"
	ansiMagenta = "\033[38;5;177m"
	ansiCyan    = "\033[38;5;80m"
	ansiOrange  = "\033[38;5;215m"
	ansiPurple  = "\033[38;5;141m"
	ansiGray    = "\033[38;5;245m"
	ansiWhite   = "\033[38;5;255m"
)

func colorCapable(f *os.File) bool {
	if f == nil {
		return false
	}
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTerminal(f)
}

var (
	stdoutColor = colorCapable(os.Stdout)
	stderrColor = colorCapable(os.Stderr)
)

func paint(enabled bool, code, s string) string {
	if !enabled || s == "" {
		return s
	}
	return code + s + ansiReset
}

func co(code, s string) string { return paint(stdoutColor, code, s) }
func ce(code, s string) string { return paint(stderrColor, code, s) }

func cBold(s string) string   { return co(ansiBold, s) }
func cBlue(s string) string   { return co(ansiBlue, s) }
func cCyan(s string) string   { return co(ansiCyan, s) }
func cGreen(s string) string  { return co(ansiGreen, s) }
func cYellow(s string) string { return co(ansiYellow, s) }
func cRed(s string) string    { return co(ansiRed, s) }
func cOrange(s string) string { return co(ansiOrange, s) }
func cPurple(s string) string { return co(ansiPurple, s) }
func cGray(s string) string   { return co(ansiGray, s) }

func cLabel(s string) string   { return co(ansiBold+ansiBlue, s) }
func cSection(s string) string { return co(ansiBold+ansiCyan, "❯ "+s) }
func cOK(s string) string      { return co(ansiBold+ansiGreen, "✓ "+s) }
func cWarn(s string) string    { return co(ansiBold+ansiYellow, "! "+s) }
func cErr(s string) string     { return co(ansiBold+ansiRed, "✗ "+s) }
func cInfo(s string) string    { return co(ansiBold+ansiBlue, "ℹ "+s) }

func issueLabel(level string) string {
	switch level {
	case "ok":
		return "[正常]"
	case "info":
		return "[提示]"
	case "warn":
		return "[警告]"
	case "error":
		return "[严重]"
	default:
		return "[信息]"
	}
}

func issueColor(level string) string {
	switch level {
	case "ok":
		return ansiGreen
	case "info":
		return ansiBlue
	case "warn":
		return ansiYellow
	case "error":
		return ansiRed
	default:
		return ansiCyan
	}
}

func printIssueList(issues []ops.Issue) {
	for _, is := range issues {
		code := issueColor(is.Level)
		badge := co(ansiBold+code, issueLabel(is.Level))
		title := co(ansiBold+code, is.Title)
		detail := co(ansiGray, is.Detail)
		fmt.Printf("  %s %s\n", badge, title)
		if strings.TrimSpace(is.Detail) != "" {
			fmt.Printf("        %s\n", detail)
		}
	}
}

var (
	logErrRe  = regexp.MustCompile(`(?i)(\b(?:error|err|fatal|panic|crit(?:ical)?|failed|failure|refused|denied|out of memory|oom)\b|错误|失败|异常|拒绝)`)
	logWarnRe = regexp.MustCompile(`(?i)(\b(?:warn(?:ing)?|timeout|timed out|retry|retrying|deprecated)\b|警告|超时|重试)`)
	logOKRe   = regexp.MustCompile(`(?i)(\b(?:started|start(?:ing)?|success(?:ful(?:ly)?)?|ok|active|enabled|listening)\b|成功|启动|已监听)`)
)

func colorizeLogText(text string) string {
	if !stdoutColor || text == "" {
		return text
	}
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for i, line := range lines {
		switch {
		case logErrRe.MatchString(line):
			lines[i] = co(ansiRed, line)
		case logWarnRe.MatchString(line):
			lines[i] = co(ansiYellow, line)
		case logOKRe.MatchString(line):
			lines[i] = co(ansiGreen, line)
		default:
			lines[i] = co(ansiWhite, line)
		}
	}
	return strings.Join(lines, "\n")
}

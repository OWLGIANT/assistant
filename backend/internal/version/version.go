// Package version 提供后端版本信息，供前端左上角展示。
//
// 字段在构建时通过 ldflags 注入（-X 方式）；未注入时回退到运行时探测 git。
package version

import (
	"os/exec"
	"strings"
)

// 以下变量在构建时由 -ldflags "-X github.com/OWLGIANT/assistant/internal/version.Version=..." 注入。
var (
	Version   = "0.1.0" // 语义版本号
	GitCommit = ""      // 短提交哈希
	GitTag    = ""      // 最近 tag（如有）
	BuildTime = ""      // 构建时间（RFC3339）
)

// Info 版本信息响应结构。
type Info struct {
	Version   string `json:"version"`
	GitCommit string `json:"git_commit"`
	GitTag    string `json:"git_tag"`
	BuildTime string `json:"build_time"`
}

// Get 返回版本信息，未注入的 git 字段回退到运行时探测。
func Get() Info {
	commit := GitCommit
	tag := GitTag
	if commit == "" {
		commit = detectGitCommit()
	}
	if tag == "" {
		tag = detectGitTag()
	}
	return Info{
		Version:   Version,
		GitCommit: commit,
		GitTag:    tag,
		BuildTime: BuildTime,
	}
}

func detectGitCommit() string {
	out, err := exec.Command("git", "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func detectGitTag() string {
	out, err := exec.Command("git", "describe", "--tags", "--always", "--dirty").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

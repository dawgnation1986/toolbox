package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

type DockerContainer struct {
	ID         string `json:"id"`
	ShortID    string `json:"short_id"`
	Name       string `json:"name"`
	Image      string `json:"image"`
	Command    string `json:"command"`
	State      string `json:"state"`
	Status     string `json:"status"`
	Ports      string `json:"ports"`
	CreatedAt  string `json:"created_at"`
	RunningFor string `json:"running_for"`
	Running    bool   `json:"running"`
	Lifecycle  string `json:"lifecycle"`
}

type DockerImage struct {
	ID           string `json:"id"`
	ShortID      string `json:"short_id"`
	Repository   string `json:"repository"`
	Tag          string `json:"tag"`
	Size         string `json:"size"`
	CreatedSince string `json:"created_since"`
	Dangling     bool   `json:"dangling"`
}

type DockerCounts struct {
	Containers int `json:"containers"`
	Running    int `json:"running"`
	Stopped    int `json:"stopped"`
	Paused     int `json:"paused"`
	Images     int `json:"images"`
}

type DockerState struct {
	Available       bool              `json:"available"`
	Message         string            `json:"message"`
	Version         string            `json:"version"`
	Containers      []DockerContainer `json:"containers"`
	Images          []DockerImage     `json:"images"`
	Counts          DockerCounts      `json:"counts"`
	ImagesTruncated bool              `json:"images_truncated"`
}

const maxDockerImages = 120

var (
	dockerRefRe = regexp.MustCompile(`^(?:[a-fA-F0-9]{6,64}|[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127})$`)
	dockerImgRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/:@-]{0,254}$`)
)

func dockerAvailable() (string, string) {
	if !commandExists("docker") {
		return "", "未安装 Docker（系统中找不到 docker 命令）"
	}
	out, err := runTimeout(5*time.Second, "docker", "version", "--format", "{{.Server.Version}}")
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 240 {
			msg = msg[:240]
		}
		return "", "Docker 服务不可用：" + msg
	}
	return strings.TrimSpace(out), ""
}

func jsonString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok {
				return s
			}
			if v != nil {
				return fmt.Sprint(v)
			}
		}
	}
	return ""
}

func parseDockerLines(out string) []map[string]any {
	var rows []map[string]any
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] != '{' {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		rows = append(rows, m)
	}
	return rows
}

func dockerContainerLifecycle(state string) string {
	switch strings.ToLower(state) {
	case "running":
		return "running"
	case "paused":
		return "paused"
	case "restarting":
		return "restarting"
	case "dead":
		return "dead"
	case "created":
		return "created"
	case "exited":
		return "exited"
	default:
		return strings.ToLower(state)
	}
}

func listDockerContainers() ([]DockerContainer, error) {
	out, err := runTimeout(10*time.Second, "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}
	var list []DockerContainer
	for _, row := range parseDockerLines(out) {
		id := jsonString(row, "ID")
		state := jsonString(row, "State")
		if state == "" {
			state = "unknown"
		}
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		lifecycle := dockerContainerLifecycle(state)
		list = append(list, DockerContainer{
			ID:         id,
			ShortID:    short,
			Name:       strings.TrimPrefix(jsonString(row, "Names"), "/"),
			Image:      jsonString(row, "Image"),
			Command:    jsonString(row, "Command"),
			State:      state,
			Status:     jsonString(row, "Status"),
			Ports:      jsonString(row, "Ports"),
			CreatedAt:  jsonString(row, "CreatedAt"),
			RunningFor: jsonString(row, "RunningFor"),
			Running:    lifecycle == "running",
			Lifecycle:  lifecycle,
		})
	}
	if list == nil {
		list = []DockerContainer{}
	}
	return list, nil
}

func listDockerImages() ([]DockerImage, bool, error) {
	out, err := runTimeout(10*time.Second, "docker", "images", "--no-trunc", "--format", "{{json .}}")
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, false, err
	}
	var list []DockerImage
	truncated := false
	for _, row := range parseDockerLines(out) {
		if len(list) >= maxDockerImages {
			truncated = true
			break
		}
		id := strings.TrimPrefix(jsonString(row, "ID"), "sha256:")
		short := id
		if len(short) > 12 {
			short = short[:12]
		}
		repo := jsonString(row, "Repository")
		tag := jsonString(row, "Tag")
		list = append(list, DockerImage{
			ID:           id,
			ShortID:      short,
			Repository:   repo,
			Tag:          tag,
			Size:         jsonString(row, "Size"),
			CreatedSince: jsonString(row, "CreatedSince"),
			Dangling:     repo == "<none>" || tag == "<none>",
		})
	}
	if list == nil {
		list = []DockerImage{}
	}
	return list, truncated, nil
}

// DockerOverview 汇总 Docker 容器、镜像与状态；Docker 未安装或未启动时返回可用性说明。
func DockerOverview() DockerState {
	res := DockerState{Containers: []DockerContainer{}, Images: []DockerImage{}}
	version, msg := dockerAvailable()
	if msg != "" {
		res.Message = msg
		return res
	}
	res.Available = true
	res.Version = version
	containers, err := listDockerContainers()
	if err != nil {
		res.Available = false
		res.Message = "读取容器列表失败：" + err.Error()
		return res
	}
	images, truncated, imgErr := listDockerImages()
	if imgErr != nil {
		truncated = false
	}
	res.Containers = containers
	res.Images = images
	res.ImagesTruncated = truncated
	res.Counts.Containers = len(containers)
	res.Counts.Images = len(images)
	for _, c := range containers {
		switch c.Lifecycle {
		case "running":
			res.Counts.Running++
		case "paused":
			res.Counts.Paused++
		default:
			res.Counts.Stopped++
		}
	}
	return res
}

func validDockerRef(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", errors.New("容器 ID 或名称不能为空")
	}
	if strings.HasPrefix(ref, "-") || !dockerRefRe.MatchString(ref) {
		return "", errors.New("容器 ID 或名称格式不正确")
	}
	return ref, nil
}

// DockerAction 对容器执行 start/stop/restart/pause/unpause/kill/remove。
func DockerAction(ref, action string) (string, error) {
	ref, err := validDockerRef(ref)
	if err != nil {
		return "", err
	}
	var args []string
	desc := ""
	switch action {
	case "start":
		args = []string{"start", ref}
		desc = "启动"
	case "stop":
		args = []string{"stop", "-t", "10", ref}
		desc = "停止"
	case "restart":
		args = []string{"restart", "-t", "10", ref}
		desc = "重启"
	case "pause":
		args = []string{"pause", ref}
		desc = "暂停"
	case "unpause":
		args = []string{"unpause", ref}
		desc = "恢复"
	case "kill":
		args = []string{"kill", ref}
		desc = "强制终止"
	case "remove":
		args = []string{"rm", "-f", ref}
		desc = "删除"
	default:
		return "", errors.New("不支持的容器操作：" + action)
	}
	out, err := runTimeout(45*time.Second, "docker", args...)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 1000 {
			msg = msg[:1000]
		}
		return "", fmt.Errorf("%s容器失败：%s", desc, msg)
	}
	if strings.TrimSpace(out) == "" {
		out = fmt.Sprintf("已%s容器 %s", desc, ref)
	}
	return strings.TrimSpace(out), nil
}

// DockerLogs 读取指定容器最近日志。
func DockerLogs(ref string, lines int) (LogResult, error) {
	ref, err := validDockerRef(ref)
	if err != nil {
		return LogResult{}, err
	}
	if lines <= 0 {
		lines = 200
	}
	if lines > 1000 {
		lines = 1000
	}
	short := ref
	if len(short) > 12 {
		short = short[:12]
	}
	out, err := runTimeout(8*time.Second, "docker", "logs", "--tail", itoa(lines), ref)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 1000 {
			msg = msg[:1000]
		}
		return LogResult{}, fmt.Errorf("读取容器日志失败：%s", msg)
	}
	if strings.TrimSpace(out) == "" {
		return LogResult{Source: "docker logs " + short, Content: "（容器暂无日志输出）"}, nil
	}
	return trimLog("docker logs "+short, out), nil
}

// DockerPull 拉取镜像。
func DockerPull(image string) (string, error) {
	image = strings.TrimSpace(image)
	if image == "" {
		return "", errors.New("请输入要拉取的镜像，例如 nginx:latest")
	}
	if strings.HasPrefix(image, "-") || !dockerImgRe.MatchString(image) || strings.ContainsAny(image, " \t\r\n") {
		return "", errors.New("镜像名称格式不正确（例如 nginx:latest 或 registry.example.com/app:v1）")
	}
	out, err := runTimeout(150*time.Second, "docker", "pull", image)
	trimmed := strings.TrimSpace(out)
	if len(trimmed) > 6000 {
		trimmed = trimmed[len(trimmed)-6000:]
	}
	if err != nil {
		if trimmed == "" {
			trimmed = err.Error()
		}
		if len(trimmed) > 1000 {
			trimmed = trimmed[:1000]
		}
		return "", fmt.Errorf("拉取镜像失败：%s", trimmed)
	}
	if trimmed == "" {
		trimmed = "镜像拉取完成"
	}
	return trimmed, nil
}

// DockerPrune 清理已停止容器或悬空镜像。
func DockerPrune(kind string) (string, error) {
	switch kind {
	case "containers", "images", "all":
	default:
		return "", errors.New("清理类型仅支持 containers、images 或 all")
	}
	var outputs []string
	runOne := func(args ...string) error {
		out, err := runTimeout(60*time.Second, "docker", args...)
		if strings.TrimSpace(out) != "" {
			outputs = append(outputs, strings.TrimSpace(out))
		}
		if err != nil {
			if strings.TrimSpace(out) != "" {
				return errors.New(strings.TrimSpace(out))
			}
			return err
		}
		return nil
	}
	if kind == "containers" || kind == "all" {
		if err := runOne("container", "prune", "-f"); err != nil {
			return strings.Join(outputs, "\n"), fmt.Errorf("清理已停止容器失败：%s", err)
		}
	}
	if kind == "images" || kind == "all" {
		if err := runOne("image", "prune", "-f"); err != nil {
			return strings.Join(outputs, "\n"), fmt.Errorf("清理悬空镜像失败：%s", err)
		}
	}
	joined := strings.TrimSpace(strings.Join(outputs, "\n"))
	if joined == "" {
		joined = "没有可清理的资源"
	}
	return joined, nil
}

func findDockerBinary() string {
	p, err := exec.LookPath("docker")
	if err != nil {
		return ""
	}
	return p
}

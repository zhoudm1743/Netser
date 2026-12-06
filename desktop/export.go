package desktop

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

func (a *App) exportMessages() {
	a.exportMessagesWith(nil, "全部消息")
}

func (a *App) exportFiltered() {
	if len(a.filtered) == 0 {
		a.setStatus("没有可导出的筛选结果")
		return
	}
	a.exportMessagesWith(append([]nettool.Message(nil), a.filtered...), "筛选结果")
}

func (a *App) exportMessagesWith(selected []nettool.Message, label string) {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}
	if selected == nil && len(a.messages) == 0 {
		a.setStatus("没有可导出的消息")
		return
	}

	filename := fmt.Sprintf("netser-%s-%s-%s.txt", sanitizeFilename(snapshot.Name), sanitizeFilename(label), time.Now().Format("20060102-150405"))
	_, err := a.uiApp.SaveFile(ui.SaveFileOptions{
		Title:       "导出消息",
		CurrentName: filename,
		Filters: []ui.FileFilter{{
			Name: "文本文件",
			Patterns: []ui.FileFilterPattern{{
				Kind:    ui.FileFilterPatternGlob,
				Pattern: "*.txt",
			}},
		}},
	}, func(path string, err error) {
		if err != nil {
			if errors.Is(err, ui.ErrDialogCanceled) {
				return
			}
			a.serviceError("导出失败", err)
			return
		}
		go func() {
			messages := selected
			if messages == nil {
				var err error
				messages, err = a.svc.AllMessages(snapshot.ID)
				if err != nil {
					a.postNotify("导出失败: "+err.Error(), ui.MessageError)
					return
				}
			}
			if err := writeExport(path, snapshot, messages); err != nil {
				a.postNotify("导出失败: "+err.Error(), ui.MessageError)
				return
			}
			a.postStatus(fmt.Sprintf("已导出%s: %s", label, path))
		}()
	})
	if err != nil {
		a.serviceError("打开导出对话框失败", err)
	}
}

func writeExport(path string, snapshot nettool.SessionSnapshot, messages []nettool.Message) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Netser 消息导出\n")
	fmt.Fprintf(&b, "会话: %s\n", snapshot.Name)
	fmt.Fprintf(&b, "类型: %s\n", kindLabel(snapshot.Kind))
	fmt.Fprintf(&b, "地址: %s\n", sessionAddress(snapshot))
	fmt.Fprintf(&b, "导出时间: %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "消息数: %d\n\n", len(messages))

	for _, message := range messages {
		fmt.Fprintf(&b, "[%s] %s",
			time.UnixMilli(message.Timestamp).Format("2006-01-02 15:04:05.000"),
			directionLabel(message.Direction),
		)
		if message.Peer != "" {
			fmt.Fprintf(&b, " %s", message.Peer)
		}
		if message.Topic != "" {
			fmt.Fprintf(&b, " [%s qos=%d retain=%v]", message.Topic, message.QoS, message.Retain)
		}
		fmt.Fprintf(&b, " (%d 字节)\n", message.ByteLength())
		fmt.Fprintf(&b, "HEX: %s\n", spacedHex(message.Data))
		if text := safeText(message.Data); text != "" {
			fmt.Fprintf(&b, "TEXT:\n%s\n", text)
		}
		b.WriteString("---\n")
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func sanitizeFilename(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		value = "session"
	}
	replacer := strings.NewReplacer(
		"/", "_", "\\", "_", ":", "_", "*", "_",
		"?", "_", "\"", "_", "<", "_", ">", "_", "|", "_",
	)
	return truncateRunes(replacer.Replace(value), 40)
}

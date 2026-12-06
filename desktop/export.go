package desktop

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhoudm1743/Netser/internal/nettool"
	"github.com/zhoudm1743/meltemi/ui"
)

func (a *App) exportMessages() {
	a.exportMessagesWithFilter(nettool.MessageFilter{}, "全部消息")
}

func (a *App) exportFiltered() {
	filter := a.currentFilter()
	label := "筛选结果"
	if !filter.Active() {
		label = "全部消息"
	}
	a.exportMessagesWithFilter(filter, label)
}

func (a *App) exportMessagesWithFilter(filter nettool.MessageFilter, label string) {
	snapshot, ok := a.currentSnapshot()
	if !ok {
		a.setStatus("请先选择一个会话")
		return
	}

	total, err := a.svc.CountMessages(snapshot.ID, filter)
	if err != nil {
		a.serviceError("统计导出消息失败", err)
		return
	}
	if total == 0 {
		a.setStatus("没有可导出的消息")
		return
	}

	filename := fmt.Sprintf("netser-%s-%s-%s.txt", sanitizeFilename(snapshot.Name), sanitizeFilename(label), time.Now().Format("20060102-150405"))
	_, err = a.uiApp.SaveFile(ui.SaveFileOptions{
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
			written, err := writeExportStream(path, snapshot, total,
				func(yield func(nettool.Message) error) error {
					return a.svc.StreamMessages(snapshot.ID, filter, yield)
				},
				func(done int) {
					a.postStatus(fmt.Sprintf("正在导出%s: %d/%d", label, done, total))
				},
			)
			if err != nil {
				a.postNotify("导出失败: "+err.Error(), ui.MessageError)
				return
			}
			a.postStatus(fmt.Sprintf("已导出%s: %s（%d 条）", label, path, written))
		}()
	})
	if err != nil {
		a.serviceError("打开导出对话框失败", err)
	}
}

// writeExportStream writes rows incrementally to a temporary file and
// renames it into place, so memory use stays flat regardless of history
// size and a failed export never leaves a partial target file.
func writeExportStream(path string, snapshot nettool.SessionSnapshot, total int,
	stream func(func(nettool.Message) error) error, progress func(int)) (int, error) {
	file, err := os.CreateTemp(filepath.Dir(path), ".netser-export-*")
	if err != nil {
		return 0, err
	}
	tempPath := file.Name()
	cleanup := func() {
		_ = file.Close()
		_ = os.Remove(tempPath)
	}
	_ = file.Chmod(0o644)

	writer := bufio.NewWriterSize(file, 64*1024)
	writeExportHeader(writer, snapshot, total)

	written := 0
	err = stream(func(message nettool.Message) error {
		writeExportMessage(writer, message)
		written++
		if progress != nil && written%500 == 0 {
			progress(written)
		}
		return nil
	})
	if err != nil {
		cleanup()
		return 0, err
	}
	writeExportFooter(writer, written)

	if err := writer.Flush(); err != nil {
		cleanup()
		return 0, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(tempPath)
		return 0, err
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return 0, err
	}
	return written, nil
}

// writeExport is the in-memory form used by the smoke test.
func writeExport(path string, snapshot nettool.SessionSnapshot, messages []nettool.Message) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	writer := bufio.NewWriterSize(file, 64*1024)
	writeExportHeader(writer, snapshot, len(messages))
	for _, message := range messages {
		writeExportMessage(writer, message)
	}
	writeExportFooter(writer, len(messages))
	if err := writer.Flush(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func writeExportHeader(w io.Writer, snapshot nettool.SessionSnapshot, total int) {
	fmt.Fprintf(w, "# Netser 消息导出\n")
	fmt.Fprintf(w, "会话: %s\n", snapshot.Name)
	fmt.Fprintf(w, "类型: %s\n", kindLabel(snapshot.Kind))
	fmt.Fprintf(w, "地址: %s\n", sessionAddress(snapshot))
	fmt.Fprintf(w, "导出时间: %s\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(w, "消息数: %d\n\n", total)
}

func writeExportMessage(w io.Writer, message nettool.Message) {
	fmt.Fprintf(w, "[%s] %s",
		time.UnixMilli(message.Timestamp).Format("2006-01-02 15:04:05.000"),
		directionLabel(message.Direction),
	)
	if message.Peer != "" {
		fmt.Fprintf(w, " %s", message.Peer)
	}
	if message.Topic != "" {
		fmt.Fprintf(w, " [%s qos=%d retain=%v]", message.Topic, message.QoS, message.Retain)
	}
	fmt.Fprintf(w, " (%d 字节)\n", message.ByteLength())
	fmt.Fprintf(w, "HEX: %s\n", spacedHex(message.Data))
	if text := safeText(message.Data); text != "" {
		fmt.Fprintf(w, "TEXT:\n%s\n", text)
	}
	fmt.Fprint(w, "---\n")
}

func writeExportFooter(w io.Writer, written int) {
	fmt.Fprintf(w, "# 实际导出 %d 条\n", written)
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
